// Command genrsrc 把 Windows 应用清单（RT_MANIFEST）打包成 Go 链接器可识别的
// COFF 资源对象（.syso），不依赖任何第三方工具（仅用标准库）。
//
// 用法（在仓库根目录）：
//
//	go run ./tools/genrsrc -manifest cmd/invoicegui/app.manifest -out cmd/invoicegui/rsrc_windows_amd64.syso
//
// 产出对象只含一个 .rsrc 节：资源目录、类型目录、名称/语言目录、数据入口与清单字节。
// 数据入口的 OffsetToData 带一条 IMAGE_REL_AMD64_ADDR32NB 重定位，由 Go 链接器
// 在写出 PE 时填入资源节的 RVA（与 windres/rsrc 的做法一致）。
package main

import (
	"encoding/binary"
	"flag"
	"fmt"
	"os"
)

const (
	rtManifest        = 24
	manifestResID     = 1
	manifestLang      = 0x0409 // en-US，FindResource 会做语言回退
	coffMachineAMD64  = 0x8664
	coffSectionRsrc   = 0x40000040 // IMAGE_SCN_CNT_INITIALIZED_DATA | IMAGE_SCN_MEM_READ
	relAMD64Addr32NB  = 3
	symClassStatic    = 3
	dirEntryToDataBit = 0x80000000
)

func align4(n int) int { return (n + 3) &^ 3 }

// buildRsrc 构造 .rsrc 节数据，并返回数据入口重定位所在的节内偏移。
func buildRsrc(manifest []byte) (data []byte, relocOffset int) {
	const (
		rootDirSize = 16 + 8 // 1 个 ID 项：资源类型
		typeDirSize = 16 + 8 // 1 个 ID 项：资源 ID
		nameDirSize = 16 + 8 // 1 个 ID 项：语言 → 数据入口
		dataEntSize = 16
	)
	rootOff := 0
	typeDirOff := rootOff + rootDirSize    // 24
	nameDirOff := typeDirOff + typeDirSize // 48
	dataEntOff := nameDirOff + nameDirSize // 72
	manifestOff := dataEntOff + dataEntSize

	data = make([]byte, align4(manifestOff+len(manifest)))

	// IMAGE_RESOURCE_DIRECTORY：Characteristics/TimeDateStamp/Major/Minor 均为 0。
	putDir := func(off int, count uint16) {
		binary.LittleEndian.PutUint16(data[off+12:], 0) // NumberOfNamedEntries
		binary.LittleEndian.PutUint16(data[off+14:], count)
	}
	putEntry := func(off int, id uint32, to uint32) {
		binary.LittleEndian.PutUint32(data[off:], id)
		binary.LittleEndian.PutUint32(data[off+4:], to)
	}

	putDir(rootOff, 1)
	putEntry(rootOff+16, rtManifest, dirEntryToDataBit|uint32(typeDirOff))

	putDir(typeDirOff, 1)
	putEntry(typeDirOff+16, manifestResID, dirEntryToDataBit|uint32(nameDirOff))

	putDir(nameDirOff, 1)
	putEntry(nameDirOff+16, manifestLang, uint32(dataEntOff))

	// IMAGE_RESOURCE_DATA_ENTRY：OffsetToData 先填节内偏移作为重定位 addend，链接时替换为 RVA。
	binary.LittleEndian.PutUint32(data[dataEntOff:], uint32(manifestOff))
	binary.LittleEndian.PutUint32(data[dataEntOff+4:], uint32(len(manifest)))
	binary.LittleEndian.PutUint32(data[dataEntOff+8:], 0)
	binary.LittleEndian.PutUint32(data[dataEntOff+12:], 0)

	copy(data[manifestOff:], manifest)
	return data, dataEntOff
}

// buildCOFF 生成只含一个 .rsrc 节的 AMD64 COFF 对象。
func buildCOFF(sectionData []byte, relocVA int) []byte {
	const (
		coffHeaderSize = 20
		sectionHdrSize = 40
		relocSize      = 10
		symSize        = 18
	)
	rawOff := coffHeaderSize + sectionHdrSize // 60，已 4 字节对齐
	paddedLen := align4(len(sectionData))
	relocOff := rawOff + paddedLen
	symOff := relocOff + relocSize + 2 // 2 字节填充，使符号表 4 字节对齐
	total := symOff + symSize + 4      // 末尾 4 字节字符串表长度

	out := make([]byte, total)

	// COFF File Header
	binary.LittleEndian.PutUint16(out[0:], coffMachineAMD64)
	binary.LittleEndian.PutUint16(out[2:], 1) // NumberOfSections
	binary.LittleEndian.PutUint32(out[4:], 0) // TimeDateStamp
	binary.LittleEndian.PutUint32(out[8:], uint32(symOff))
	binary.LittleEndian.PutUint32(out[12:], 1) // NumberOfSymbols（节符号）
	binary.LittleEndian.PutUint16(out[16:], 0) // SizeOfOptionalHeader
	binary.LittleEndian.PutUint16(out[18:], 0) // Characteristics

	// Section Header：.rsrc
	sec := out[coffHeaderSize:]
	copy(sec[0:8], ".rsrc\x00\x00\x00")
	binary.LittleEndian.PutUint32(sec[8:], 0)                         // VirtualSize
	binary.LittleEndian.PutUint32(sec[12:], 0)                        // VirtualAddress
	binary.LittleEndian.PutUint32(sec[16:], uint32(len(sectionData))) // SizeOfRawData
	binary.LittleEndian.PutUint32(sec[20:], uint32(rawOff))           // PointerToRawData
	binary.LittleEndian.PutUint32(sec[24:], uint32(relocOff))         // PointerToRelocations
	binary.LittleEndian.PutUint32(sec[28:], 0)                        // PointerToLinenumbers
	binary.LittleEndian.PutUint16(sec[32:], 1)                        // NumberOfRelocations
	binary.LittleEndian.PutUint16(sec[34:], 0)                        // NumberOfLinenumbers
	binary.LittleEndian.PutUint32(sec[36:], coffSectionRsrc)          // Characteristics

	// 节数据
	copy(out[rawOff:], sectionData)

	// 重定位：IMAGE_REL_AMD64_ADDR32NB @ relocVA，指向符号表第 0 项（.rsrc 节符号）
	binary.LittleEndian.PutUint32(out[relocOff:], uint32(relocVA))
	binary.LittleEndian.PutUint32(out[relocOff+4:], 0) // SymbolTableIndex
	binary.LittleEndian.PutUint16(out[relocOff+8:], relAMD64Addr32NB)

	// 符号表：节符号 .rsrc（Value=0, SectionNumber=1, Type=0, StorageClass=STATIC）
	sym := out[symOff:]
	copy(sym[0:8], ".rsrc\x00\x00\x00")
	binary.LittleEndian.PutUint32(sym[8:], 0)
	binary.LittleEndian.PutUint16(sym[12:], 1)
	binary.LittleEndian.PutUint16(sym[14:], 0)
	sym[16] = symClassStatic
	sym[17] = 0 // NumberOfAuxSymbols

	// 字符串表：仅含长度字段
	binary.LittleEndian.PutUint32(out[symOff+symSize:], 4)
	return out
}

func main() {
	manifestPath := flag.String("manifest", "cmd/invoicegui/app.manifest", "输入清单文件")
	outPath := flag.String("out", "cmd/invoicegui/rsrc_windows_amd64.syso", "输出 COFF 对象")
	flag.Parse()

	manifest, err := os.ReadFile(*manifestPath)
	if err != nil {
		fail(err)
	}
	if len(manifest) == 0 {
		fail(fmt.Errorf("manifest 为空: %s", *manifestPath))
	}
	rsrc, relocVA := buildRsrc(manifest)
	obj := buildCOFF(rsrc, relocVA)
	if err := os.WriteFile(*outPath, obj, 0o644); err != nil {
		fail(err)
	}
	fmt.Printf("genrsrc: wrote %s (%d bytes, manifest %d bytes)\n", *outPath, len(obj), len(manifest))
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "genrsrc:", err)
	os.Exit(1)
}
