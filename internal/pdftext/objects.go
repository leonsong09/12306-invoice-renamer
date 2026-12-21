// Package pdftext 提供零第三方依赖的最小 PDF 解析与文本抽取实现。
// 仅覆盖报销票据（滴滴行程单等）所需的子集：对象扫描、/ObjStm 对象流、
// FlateDecode（含 PNG Predictor）、/EmbeddedFile 附件、Type0 + ToUnicode 文本抽取。
package pdftext

import (
	"bytes"
	"compress/flate"
	"compress/zlib"
	"encoding/ascii85"
	"errors"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
)

var (
	ErrEncryptedPDF          = errors.New("PDF 已加密，暂不支持")
	ErrNoExtractableText     = errors.New("未提取到有效文本（可能是扫描件或图片型 PDF）")
	ErrUnsupportedFontEncode = errors.New("PDF 字体缺少 ToUnicode 映射，无法解码中文")
	ErrCorruptPDF            = errors.New("PDF 解析失败")
)

// Obj 是一个顶层或对象流内展开得到的 PDF 间接对象。
type Obj struct {
	Num       int
	Gen       int
	Dict      []byte // 对象体（含字典部分，不含 stream 数据）
	Stream    []byte // 原始（未解码）stream 数据
	HasStream bool
	Offset    int // 在文件中的大致偏移，用于增量更新覆盖判断
}

// Store 是 PDF 对象存储。
type Store struct {
	data []byte
	objs map[int]*Obj
}

// ParseStore 扫描 PDF 顶层对象并展开 /ObjStm 对象流。
func ParseStore(data []byte) (*Store, error) {
	if len(data) < 8 || !bytes.Contains(data[:minInt(len(data), 1024)], []byte("%PDF-")) {
		return nil, ErrCorruptPDF
	}
	if bytes.Contains(data, []byte("/Encrypt")) {
		return nil, ErrEncryptedPDF
	}
	s := &Store{data: data, objs: make(map[int]*Obj)}
	s.scanTopLevel()
	if len(s.objs) == 0 {
		return nil, ErrCorruptPDF
	}
	s.expandObjStms()
	return s, nil
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func isPDFSpace(b byte) bool {
	switch b {
	case 0x00, 0x09, 0x0A, 0x0C, 0x0D, 0x20:
		return true
	}
	return false
}

func isPDFDelim(b byte) bool {
	if isPDFSpace(b) {
		return true
	}
	switch b {
	case '(', ')', '<', '>', '[', ']', '{', '}', '/', '%':
		return true
	}
	return false
}

func skipSpaces(b []byte, i int) int {
	for i < len(b) && isPDFSpace(b[i]) {
		i++
	}
	return i
}

func isKeywordAt(b []byte, idx int, kw string) bool {
	if idx < 0 || idx+len(kw) > len(b) {
		return false
	}
	if string(b[idx:idx+len(kw)]) != kw {
		return false
	}
	if idx > 0 && !isPDFDelim(b[idx-1]) {
		return false
	}
	if idx+len(kw) < len(b) && !isPDFDelim(b[idx+len(kw)]) {
		return false
	}
	return true
}

func (s *Store) scanTopLevel() {
	kw := []byte("obj")
	pos := 0
	for pos < len(s.data) {
		rel := bytes.Index(s.data[pos:], kw)
		if rel < 0 {
			return
		}
		abs := pos + rel
		pos = abs + len(kw)
		if !isKeywordAt(s.data, abs, "obj") {
			continue
		}
		// 向前找 "N G obj"
		j := abs - 1
		for j >= 0 && isPDFSpace(s.data[j]) {
			j--
		}
		gEnd := j + 1
		for j >= 0 && s.data[j] >= '0' && s.data[j] <= '9' {
			j--
		}
		gStart := j + 1
		if gStart == gEnd {
			continue
		}
		for j >= 0 && isPDFSpace(s.data[j]) {
			j--
		}
		nEnd := j + 1
		for j >= 0 && s.data[j] >= '0' && s.data[j] <= '9' {
			j--
		}
		nStart := j + 1
		if nStart == nEnd {
			continue
		}
		num, err1 := strconv.Atoi(string(s.data[nStart:nEnd]))
		gen, err2 := strconv.Atoi(string(s.data[gStart:gEnd]))
		if err1 != nil || err2 != nil || num <= 0 {
			continue
		}

		bodyStart := skipSpaces(s.data, abs+len(kw))
		obj := s.parseObjectBody(num, gen, bodyStart, abs)
		if obj == nil {
			continue
		}
		// 增量更新：后出现的同名对象覆盖先出现的
		s.objs[num] = obj
	}
}

func (s *Store) parseObjectBody(num, gen, bodyStart, abs int) *Obj {
	if bodyStart >= len(s.data) {
		return nil
	}
	o := &Obj{Num: num, Gen: gen, Offset: abs}

	endObjRel := bytes.Index(s.data[bodyStart:], []byte("endobj"))
	limit := len(s.data)
	if endObjRel >= 0 {
		limit = bodyStart + endObjRel
	}

	streamIdx := -1
	search := bodyStart
	for search < limit {
		rel := bytes.Index(s.data[search:limit], []byte("stream"))
		if rel < 0 {
			break
		}
		k := search + rel
		if isKeywordAt(s.data, k, "stream") {
			streamIdx = k
			break
		}
		search = k + len("stream")
	}

	if streamIdx < 0 {
		o.Dict = bytes.TrimSpace(s.data[bodyStart:limit])
		return o
	}

	o.Dict = bytes.TrimSpace(s.data[bodyStart:streamIdx])
	o.HasStream = true

	// "stream" 关键字后按规范只跳过水平空白与一个 EOL，避免吞掉正文开头的空白/0x00 字节。
	dataStart := streamIdx + len("stream")
	for dataStart < len(s.data) && (s.data[dataStart] == ' ' || s.data[dataStart] == '\t') {
		dataStart++
	}
	if dataStart < len(s.data) && s.data[dataStart] == '\r' {
		dataStart++
		if dataStart < len(s.data) && s.data[dataStart] == '\n' {
			dataStart++
		}
	} else if dataStart < len(s.data) && s.data[dataStart] == '\n' {
		dataStart++
	}

	streamEnd := -1
	if v, ok := keyValue(o.Dict, "/Length"); ok {
		if n, ok2 := parseRefInt(v); ok2 {
			if n >= 0 && dataStart+n <= len(s.data) {
				after := skipSpaces(s.data, dataStart+n)
				if bytes.HasPrefix(s.data[after:], []byte("endstream")) {
					streamEnd = dataStart + n
				}
			}
		}
	}
	if streamEnd < 0 {
		rel := bytes.Index(s.data[dataStart:], []byte("endstream"))
		if rel < 0 {
			streamEnd = len(s.data)
		} else {
			streamEnd = dataStart + rel
			// 去掉 endstream 前可能的 EOL
			for streamEnd > dataStart && (s.data[streamEnd-1] == '\n' || s.data[streamEnd-1] == '\r') {
				streamEnd--
			}
		}
	}
	if streamEnd > len(s.data) {
		streamEnd = len(s.data)
	}
	if streamEnd < dataStart {
		streamEnd = dataStart
	}
	o.Stream = s.data[dataStart:streamEnd]
	return o
}

func (s *Store) expandObjStms() {
	nums := make([]int, 0, len(s.objs))
	for n := range s.objs {
		nums = append(nums, n)
	}
	sort.Ints(nums)
	for _, n := range nums {
		o := s.objs[n]
		if o == nil || !o.HasStream {
			continue
		}
		if !strings.EqualFold(nameOfValue(mustKey(o.Dict, "/Type")), "ObjStm") {
			continue
		}
		data, err := s.StreamBytes(o)
		if err != nil {
			continue
		}
		cnt, _ := keyInt(o.Dict, "/N")
		first, _ := keyInt(o.Dict, "/First")
		if cnt <= 0 || first <= 0 || first > len(data) {
			continue
		}
		hdr := string(data[:first])
		fields := strings.Fields(hdr)
		if len(fields) < cnt*2 {
			continue
		}
		type pair struct {
			num int
			off int
		}
		pairs := make([]pair, 0, cnt)
		for i := 0; i < cnt; i++ {
			pn, e1 := strconv.Atoi(fields[i*2])
			po, e2 := strconv.Atoi(fields[i*2+1])
			if e1 != nil || e2 != nil {
				break
			}
			pairs = append(pairs, pair{num: pn, off: po})
		}
		for i, p := range pairs {
			start := first + p.off
			end := len(data)
			if i+1 < len(pairs) {
				end = first + pairs[i+1].off
			}
			if start < 0 || start > len(data) || end > len(data) || end < start {
				continue
			}
			if _, exists := s.objs[p.num]; exists {
				continue // 顶层对象优先
			}
			body := bytes.TrimSpace(data[start:end])
			if len(body) == 0 {
				continue
			}
			s.objs[p.num] = &Obj{Num: p.num, Gen: 0, Dict: body, Offset: o.Offset}
		}
	}
}

// Get 返回指定对象号的顶层对象。
func (s *Store) Get(num int) *Obj {
	return s.objs[num]
}

// All 返回按对象号排序的全部对象。
func (s *Store) All() []*Obj {
	nums := make([]int, 0, len(s.objs))
	for n := range s.objs {
		nums = append(nums, n)
	}
	sort.Ints(nums)
	out := make([]*Obj, 0, len(nums))
	for _, n := range nums {
		out = append(out, s.objs[n])
	}
	return out
}

func mustKey(dict []byte, key string) []byte {
	v, _ := keyValue(dict, key)
	return v
}

func keyValue(dict []byte, key string) ([]byte, bool) {
	if !strings.HasPrefix(key, "/") {
		key = "/" + key
	}
	pos := 0
	for pos < len(dict) {
		rel := bytes.Index(dict[pos:], []byte(key))
		if rel < 0 {
			return nil, false
		}
		abs := pos + rel
		end := abs + len(key)
		okStart := abs == 0 || isPDFDelim(dict[abs-1])
		okEnd := end >= len(dict) || isPDFDelim(dict[end])
		if !okStart || !okEnd {
			pos = abs + 1
			continue
		}
		val, ok := parseValueAt(dict, skipSpaces(dict, end))
		if !ok {
			pos = abs + 1
			continue
		}
		return val, true
	}
	return nil, false
}

func parseValueAt(b []byte, i int) ([]byte, bool) {
	if i >= len(b) {
		return nil, false
	}
	switch b[i] {
	case '<':
		if i+1 < len(b) && b[i+1] == '<' {
			end := matchDict(b, i)
			if end < 0 {
				return nil, false
			}
			return b[i:end], true
		}
		end := matchHex(b, i)
		if end < 0 {
			return nil, false
		}
		return b[i:end], true
	case '[':
		end := matchArray(b, i)
		if end < 0 {
			return nil, false
		}
		return b[i:end], true
	case '(':
		end := matchLiteral(b, i)
		if end < 0 {
			return nil, false
		}
		return b[i:end], true
	case '/':
		j := i + 1
		for j < len(b) && !isPDFDelim(b[j]) {
			j++
		}
		return b[i:j], true
	default:
		j := i
		for j < len(b) && !isPDFDelim(b[j]) {
			j++
		}
		if j == i {
			return nil, false
		}
		// 可能是 "N G R" 间接引用
		k := skipSpaces(b, j)
		n1start := k
		for k < len(b) && b[k] >= '0' && b[k] <= '9' {
			k++
		}
		if k > n1start {
			k2 := skipSpaces(b, k)
			if k2 < len(b) && b[k2] == 'R' && (k2+1 >= len(b) || isPDFDelim(b[k2+1])) {
				return b[i : k2+1], true
			}
		}
		return b[i:j], true
	}
}

func matchDict(b []byte, i int) int {
	depth := 0
	for j := i; j < len(b); {
		if j+1 < len(b) && b[j] == '<' && b[j+1] == '<' {
			depth++
			j += 2
			continue
		}
		if j+1 < len(b) && b[j] == '>' && b[j+1] == '>' {
			depth--
			j += 2
			if depth == 0 {
				return j
			}
			continue
		}
		if b[j] == '(' {
			j = matchLiteral(b, j)
			if j < 0 {
				return -1
			}
			continue
		}
		if b[j] == '<' {
			j = matchHex(b, j)
			if j < 0 {
				return -1
			}
			continue
		}
		j++
	}
	return -1
}

func matchHex(b []byte, i int) int {
	for j := i + 1; j < len(b); j++ {
		if b[j] == '>' {
			return j + 1
		}
	}
	return -1
}

func matchArray(b []byte, i int) int {
	depth := 0
	for j := i; j < len(b); {
		switch b[j] {
		case '[':
			depth++
			j++
		case ']':
			depth--
			j++
			if depth == 0 {
				return j
			}
		case '(':
			j = matchLiteral(b, j)
			if j < 0 {
				return -1
			}
		case '<':
			if j+1 < len(b) && b[j+1] == '<' {
				j = matchDict(b, j)
			} else {
				j = matchHex(b, j)
			}
			if j < 0 {
				return -1
			}
		default:
			j++
		}
	}
	return -1
}

func matchLiteral(b []byte, i int) int {
	depth := 1
	for j := i + 1; j < len(b); j++ {
		switch b[j] {
		case '\\':
			j++
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return j + 1
			}
		}
	}
	return -1
}

// splitTopLevel 将数组/字典内容切成顶层 token。
func splitTopLevel(b []byte) [][]byte {
	var out [][]byte
	i := 0
	for i < len(b) {
		i = skipSpaces(b, i)
		if i >= len(b) {
			break
		}
		val, ok := parseValueAt(b, i)
		if !ok {
			i++
			continue
		}
		out = append(out, val)
		i += len(val)
	}
	return out
}

func nameOfValue(v []byte) string {
	if len(v) > 0 && v[0] == '/' {
		return string(v[1:])
	}
	return ""
}

func parseRefInt(v []byte) (int, bool) {
	// 只解析直接整数；间接引用 "N G R"（如 /Length 12 0 R）由调用方回退处理，
	// 不能把对象号 N 误当成数值。
	if len(v) == 0 || v[0] == '[' || v[0] == '<' || v[0] == '/' {
		return 0, false
	}
	f := strings.Fields(string(v))
	if len(f) != 1 {
		return 0, false
	}
	n, err := strconv.Atoi(f[0])
	if err != nil {
		return 0, false
	}
	return n, true
}

// parseRef 解析 "N G R" 形式的间接引用，返回对象号。
func parseRef(v []byte) (int, bool) {
	f := strings.Fields(string(v))
	if len(f) != 3 || f[2] != "R" {
		return 0, false
	}
	n, err := strconv.Atoi(f[0])
	if err != nil {
		return 0, false
	}
	return n, true
}

func parseRefs(v []byte) []int {
	if len(v) == 0 {
		return nil
	}
	if v[0] == '[' {
		inner := v[1:]
		if len(inner) > 0 && inner[len(inner)-1] == ']' {
			inner = inner[:len(inner)-1]
		}
		toks := splitTopLevel(inner)
		var out []int
		for _, tok := range toks {
			if n, ok := parseRef(tok); ok {
				out = append(out, n)
				continue
			}
			if n, ok := parseRefInt(tok); ok {
				out = append(out, n)
			}
		}
		return out
	}
	if n, ok := parseRef(v); ok {
		return []int{n}
	}
	if n, ok := parseRefInt(v); ok {
		return []int{n}
	}
	return nil
}

func keyInt(dict []byte, key string) (int, bool) {
	v, ok := keyValue(dict, key)
	if !ok {
		return 0, false
	}
	return parseRefInt(v)
}

func keyName(dict []byte, key string) string {
	v, ok := keyValue(dict, key)
	if !ok {
		return ""
	}
	return nameOfValue(v)
}

func keyRef(dict []byte, key string) (int, bool) {
	v, ok := keyValue(dict, key)
	if !ok {
		return 0, false
	}
	return parseRef(v)
}

func keyRefs(dict []byte, key string) []int {
	v, ok := keyValue(dict, key)
	if !ok {
		return nil
	}
	return parseRefs(v)
}

// keyDict 返回 /Key 指向的字典字节（内联或间接引用指向的对象体）。
func (s *Store) keyDict(dict []byte, key string) []byte {
	v, ok := keyValue(dict, key)
	if !ok {
		return nil
	}
	if len(v) >= 2 && v[0] == '<' && v[1] == '<' {
		return v
	}
	if n, ok := parseRef(v); ok {
		if o := s.Get(n); o != nil {
			return o.Dict
		}
	}
	return nil
}

// StreamBytes 按 /Filter 链解码对象 stream。
func (s *Store) StreamBytes(o *Obj) ([]byte, error) {
	if o == nil || !o.HasStream {
		return nil, errors.New("对象没有 stream")
	}
	filters := keyFilterNames(o.Dict)
	out := o.Stream
	for _, f := range filters {
		switch f {
		case "FlateDecode", "Fl":
			dec, err := inflateBytes(out)
			if err != nil {
				return nil, err
			}
			out = applyPredictor(o.Dict, dec)
		case "ASCIIHexDecode", "AHx":
			dec, err := decodeASCIIHex(out)
			if err != nil {
				return nil, err
			}
			out = dec
		case "ASCII85Decode", "A85":
			dec, err := decodeASCII85(out)
			if err != nil {
				return nil, err
			}
			out = dec
		default:
			return nil, fmt.Errorf("不支持的 PDF 过滤器: %s", f)
		}
	}
	return out, nil
}

func keyFilterNames(dict []byte) []string {
	v, ok := keyValue(dict, "/Filter")
	if !ok {
		return nil
	}
	if len(v) > 0 && v[0] == '[' {
		inner := v[1:]
		if len(inner) > 0 && inner[len(inner)-1] == ']' {
			inner = inner[:len(inner)-1]
		}
		var names []string
		for _, tok := range splitTopLevel(inner) {
			if n := nameOfValue(tok); n != "" {
				names = append(names, n)
			}
		}
		return names
	}
	if n := nameOfValue(v); n != "" {
		return []string{n}
	}
	return nil
}

const maxDecompressedStream = 64 << 20 // 单个流解压上限 64MB，防 Flate 炸弹

func inflateBytes(data []byte) ([]byte, error) {
	if len(data) == 0 {
		return nil, errors.New("空 stream")
	}
	if r, err := zlib.NewReader(bytes.NewReader(data)); err == nil {
		out, err2 := io.ReadAll(io.LimitReader(r, maxDecompressedStream+1))
		_ = r.Close()
		if err2 == nil {
			if len(out) > maxDecompressedStream {
				return nil, errors.New("FlateDecode 解压后超过上限")
			}
			return out, nil
		}
	}
	fr := flate.NewReader(bytes.NewReader(data))
	out, err := io.ReadAll(io.LimitReader(fr, maxDecompressedStream+1))
	_ = fr.Close()
	if err != nil {
		return nil, errors.New("FlateDecode 解压失败")
	}
	if len(out) > maxDecompressedStream {
		return nil, errors.New("FlateDecode 解压后超过上限")
	}
	return out, nil
}

func decodeASCIIHex(data []byte) ([]byte, error) {
	var sb bytes.Buffer
	for _, c := range data {
		if c == '>' {
			break
		}
		if isPDFSpace(c) {
			continue
		}
		sb.WriteByte(c)
	}
	s := sb.String()
	if len(s)%2 == 1 {
		s += "0"
	}
	out := make([]byte, len(s)/2)
	for i := 0; i < len(out); i++ {
		hi := hexVal(s[i*2])
		lo := hexVal(s[i*2+1])
		if hi < 0 || lo < 0 {
			return nil, errors.New("非法 ASCIIHex 数据")
		}
		out[i] = byte(hi<<4 | lo)
	}
	return out, nil
}

func hexVal(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10
	}
	return -1
}

func decodeASCII85(data []byte) ([]byte, error) {
	s := bytes.TrimSpace(data)
	if bytes.HasPrefix(s, []byte("<~")) {
		s = s[2:]
	}
	if idx := bytes.Index(s, []byte("~>")); idx >= 0 {
		s = s[:idx]
	}
	dst := make([]byte, len(s)*4/5+8)
	n, _, err := ascii85.Decode(dst, s, true)
	if err != nil {
		return nil, errors.New("ASCII85Decode 失败")
	}
	return dst[:n], nil
}

func applyPredictor(dict []byte, data []byte) []byte {
	parms, ok := keyValue(dict, "/DecodeParms")
	if !ok {
		return data
	}
	var pd []byte
	if len(parms) >= 2 && parms[0] == '<' && parms[1] == '<' {
		pd = parms
	} else if len(parms) > 0 && parms[0] == '[' {
		inner := parms[1 : len(parms)-1]
		for _, t := range splitTopLevel(inner) {
			if len(t) >= 2 && t[0] == '<' && t[1] == '<' {
				pd = t
				break
			}
		}
	}
	if pd == nil {
		return data
	}
	pred, _ := keyInt(pd, "/Predictor")
	if pred <= 1 {
		return data
	}
	colors, _ := keyInt(pd, "/Colors")
	if colors <= 0 {
		colors = 1
	}
	bpc, _ := keyInt(pd, "/BitsPerComponent")
	if bpc <= 0 {
		bpc = 8
	}
	cols, _ := keyInt(pd, "/Columns")
	if cols <= 0 {
		cols = 1
	}
	// 先校验参数再相乘/分配，防畸形 /Columns 导致 OOM 或整数溢出。
	if colors < 1 || colors > 32 || bpc < 1 || bpc > 16 || cols < 1 || cols > 65536 {
		return data
	}
	bpp := (colors*bpc + 7) / 8
	rowLen := (colors*bpc*cols + 7) / 8
	if rowLen <= 0 || bpp <= 0 || rowLen > 1<<20 || rowLen > len(data) {
		return data
	}

	if pred == 2 {
		if bpc != 8 {
			return data
		}
		for r := 0; r+rowLen <= len(data); r += rowLen {
			for i := bpp; i < rowLen; i++ {
				data[r+i] += data[r+i-bpp]
			}
		}
		return data
	}
	if pred < 10 || pred > 15 {
		return data
	}
	stride := rowLen + 1
	var out []byte
	prev := make([]byte, rowLen)
	for r := 0; r+stride <= len(data); r += stride {
		ft := data[r]
		row := make([]byte, rowLen)
		copy(row, data[r+1:r+stride])
		for i := 0; i < rowLen; i++ {
			var left, up, upleft byte
			if i >= bpp {
				left = row[i-bpp]
			}
			up = prev[i]
			if i >= bpp {
				upleft = prev[i-bpp]
			}
			switch ft {
			case 0:
			case 1:
				row[i] += left
			case 2:
				row[i] += up
			case 3:
				row[i] += byte((int(left) + int(up)) / 2)
			case 4:
				row[i] += paeth(left, up, upleft)
			}
		}
		out = append(out, row...)
		prev = row
	}
	if len(out) == 0 {
		return data
	}
	return out
}

func paeth(a, b, c byte) byte {
	ia, ib, ic := int(a), int(b), int(c)
	p := ia + ib - ic
	pa := absInt(p - ia)
	pb := absInt(p - ib)
	pc := absInt(p - ic)
	if pa <= pb && pa <= pc {
		return a
	}
	if pb <= pc {
		return b
	}
	return c
}

func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
