package sponsor

import (
	"errors"
	"io/fs"
	"testing"
)

func TestMissingImagesAreSoftError(t *testing.T) {
	for _, name := range []string{WeChatFile, AliPayFile} {
		b, err := Read(name)
		if err == nil {
			if len(b) == 0 || !Exists(name) {
				t.Fatalf("%s: Read succeeded but content is empty/Exists=false", name)
			}
			continue
		}
		if !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("%s: Read error = %v, want fs.ErrNotExist when image absent", name, err)
		}
		if Exists(name) {
			t.Fatalf("%s: Exists=true while Read failed", name)
		}
	}
	if _, err := Read("__never_exists__.png"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("unknown name error = %v, want fs.ErrNotExist", err)
	}
}

func TestFileNamesMatchConvention(t *testing.T) {
	if WeChatFile != "wechat.png" || AliPayFile != "alipay.png" {
		t.Fatalf("sponsor file names changed: %q / %q", WeChatFile, AliPayFile)
	}
}
