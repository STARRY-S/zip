package zip

import (
	"encoding/binary"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"
	"testing"
)

var overwriteTestsOriginal = []WriteTest{
	{
		Name:   "foo",
		Data:   []byte("short data"), // overwrite the short file to large file
		Method: Store,
		Mode:   0666,
	},
	{
		Name: "foo2",
		// overwrite large file to short file
		Data: []byte("long-data--------------------------------------------------" +
			"--------------------------------------------------------------------" +
			"--------------------------------------------------------------------" +
			"--------------------------------------------------------------------" +
			"--------------------------------------------------------------------"),
		Method: Store,
		Mode:   0666,
	},
	{
		Name:   "bar",
		Data:   nil, // large data set in the test
		Method: Deflate,
		Mode:   0644,
	},
	{
		Name:   "setuid",
		Data:   []byte("setuid file"),
		Method: Deflate,
		Mode:   0755 | fs.ModeSetuid,
	},
	{
		Name:   "setgid",
		Data:   []byte("setgid file"),
		Method: Deflate,
		Mode:   0755 | fs.ModeSetgid,
	},
	{
		Name:   "symlink",
		Data:   []byte("../link/target"),
		Method: Deflate,
		Mode:   0755 | fs.ModeSymlink,
	},
	{
		Name:   "device",
		Data:   []byte("device file"),
		Method: Deflate,
		Mode:   0755 | fs.ModeDevice,
	},
	{
		Name:   "chardevice",
		Data:   []byte("char device file"),
		Method: Deflate,
		Mode:   0755 | fs.ModeDevice | fs.ModeCharDevice,
	},
}

var overwriteTestsReplaced = []WriteTest{
	{
		Name:   "foo",
		Data:   []byte("replaced-long-data"),
		Method: Store,
		Mode:   0666,
	},
	{
		Name:   "foo2",
		Data:   []byte("replaced-short-data"),
		Method: Store,
		Mode:   0666,
	},
	{
		Name:   "bar",
		Data:   nil, // large data set in the test
		Method: Deflate,
		Mode:   0644,
	},
	{
		Name:   "setuid",
		Data:   []byte("setuid file"),
		Method: Deflate,
		Mode:   0755 | fs.ModeSetuid,
	},
	{
		Name:   "setgid",
		Data:   []byte("setgid file"),
		Method: Deflate,
		Mode:   0755 | fs.ModeSetgid,
	},
	{
		Name:   "symlink",
		Data:   []byte("../link/target"),
		Method: Deflate,
		Mode:   0755 | fs.ModeSymlink,
	},
	{
		Name:   "device",
		Data:   []byte("device file"),
		Method: Deflate,
		Mode:   0755 | fs.ModeDevice,
	},
	{
		Name:   "chardevice",
		Data:   []byte("char device file"),
		Method: Deflate,
		Mode:   0755 | fs.ModeDevice | fs.ModeCharDevice,
	},
}

func TestUpdater(t *testing.T) {
	// init a empty zip file
	f, err := os.CreateTemp("", "test-*.zip")
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("create test zip file %q", f.Name())
	defer func() {
		if err := f.Close(); err != nil {
			t.Error(err)
		}
		if err := os.Remove(f.Name()); err != nil {
			t.Error(err)
		}
		t.Logf("delete %q", f.Name())
	}()
	w := NewWriter(f)
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	u, err := NewUpdater(f)
	if err != nil {
		t.Fatal(err)
	}
	for _, wt := range writeTests {
		testAppend(t, u, &wt, APPEND_MODE_KEEP_ORIGINAL)
	}
	if err := u.Close(); err != nil {
		t.Fatal(err)
	}

	// read it back
	size, err := f.Seek(0, io.SeekEnd)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	r, err := NewReader(f, size)
	if err != nil {
		t.Fatal(err)
	}
	for i, wt := range writeTests {
		testReadFile(t, r.File[i], &wt)
	}
}

func TestUpdaterOverwrite(t *testing.T) {
	// init zip file
	f, err := os.CreateTemp("", "test-*.zip")
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("create test zip file %q", f.Name())
	defer func() {
		if err := f.Close(); err != nil {
			t.Error(err)
		}
		if err := os.Remove(f.Name()); err != nil {
			t.Error(err)
		}
		t.Logf("delete %q", f.Name())
	}()
	w := NewWriter(f)
	for _, wt := range overwriteTestsOriginal {
		// write files when create zip
		testCreate(t, w, &wt)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	u, err := NewUpdater(f)
	if err != nil {
		t.Fatal(err)
	}
	for _, wt := range overwriteTestsReplaced {
		// replace (overwrite) files when create zip
		testAppend(t, u, &wt, APPEND_MODE_OVERWRITE)
	}
	if err := u.Close(); err != nil {
		t.Fatal(err)
	}

	// read it back
	size, err := f.Seek(0, io.SeekEnd)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	r, err := NewReader(f, size)
	if err != nil {
		t.Fatal(err)
	}
	for i, wt := range overwriteTestsReplaced {
		testReadFile(t, r.File[i], &wt)
	}
}

func testAppend(t *testing.T, u *Updater, ut *WriteTest, mode AppendMode) {
	header := &FileHeader{
		Name:   ut.Name,
		Method: ut.Method,
	}
	if ut.Mode != 0 {
		header.SetMode(ut.Mode)
	}
	f, err := u.AppendHeader(header, mode)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.Write(ut.Data)
	if err != nil {
		t.Fatal(err)
	}
}

// TestUpdateComment is test for EOCD comment read/write.
func TestUpdateComment(t *testing.T) {
	var tests = []struct {
		comment string
		ok      bool
	}{
		{"hi, hello", true},
		{"hi, こんにちわ", true},
		{strings.Repeat("a", uint16max), true},
		{strings.Repeat("a", uint16max+1), false},
	}

	for i, test := range tests {
		t.Run(fmt.Sprintf("%d", i), func(t *testing.T) {
			// init a empty zip file
			f, err := os.CreateTemp("", "test-*.zip")
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				if err := f.Close(); err != nil {
					t.Error(err)
				}
				if err := os.Remove(f.Name()); err != nil {
					t.Error(err)
				}
			}()
			w := NewWriter(f)
			if err := w.SetComment(strings.Repeat("x", 100)); err != nil {
				t.Fatalf("SetComment: unexpected error %v", err)
			}
			fileComment := strings.Repeat("a", 100)
			fw, err := w.CreateHeader(&FileHeader{
				Name:    "1.txt",
				Comment: fileComment,
			})
			if err != nil {
				t.Fatal(err)
			}
			fw.Write([]byte("123"))

			if err := w.Close(); err != nil {
				t.Fatal(err)
			}

			// Update zip file header
			u, err := NewUpdater(f)
			if err != nil {
				t.Fatal(err)
			}
			if err := u.SetComment(test.comment); err != nil {
				if test.ok {
					t.Fatalf("updater.SetComment: unexpected error %v", err)
				}
				return
			} else {
				if !test.ok {
					t.Fatalf("updater.SetComment: unexpected success, want error")
				}
			}
			if err := u.Close(); err != nil {
				t.Fatal(err)
			}

			// read it back
			size, err := f.Seek(0, io.SeekEnd)
			if err != nil {
				t.Fatal(err)
			}
			r, err := NewReader(f, size)
			if err != nil {
				t.Fatal(err)
			}
			if r.Comment != test.comment {
				t.Fatalf("Reader.Comment: got %v, want %v", r.Comment, test.comment)
			}
			if len(r.File) != 1 {
				t.Fatal("should have 1 file in zip")
			}
			zipFile := r.File[0]
			if zipFile.Name != "1.txt" {
				t.Fatal("zip filename mismatch")
			}
			if zipFile.Comment != fileComment {
				t.Fatal("zip file comment mismatch")
			}
			rc, err := zipFile.Open()
			if err != nil {
				t.Fatal("failed to open zip file")
			}
			zipFileContent, err := io.ReadAll(rc)
			if err != nil {
				t.Fatal("failed to read zip file")
			}
			rc.Close()
			if string(zipFileContent) != "123" {
				t.Fatal("zip file content mismatch")
			}
		})
	}
}

// Ensure the directory record is at the end of the zip file
// https://github.com/STARRY-S/zip/issues/3
func TestDirectorySizeShrinked(t *testing.T) {
	const (
		comment = "abcdeabcdeabcdeabcdeabcde"
		data    = "1234567890"

		newComment = "A"
		newData    = "B"
	)
	// init a empty zip file
	f, err := os.CreateTemp("", "test-*.zip")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := f.Close(); err != nil {
			t.Error(err)
		}
		if err := os.Remove(f.Name()); err != nil {
			t.Error(err)
		}
	}()
	zw := NewWriter(f)
	if err := zw.SetComment(comment); err != nil {
		t.Fatalf("SetComment: unexpected error %v", err)
	}
	for i := range 10 {
		name := fmt.Sprintf("%d.txt", i)
		fw, err := zw.CreateHeader(&FileHeader{
			Name:    name,
			Comment: comment,
			Method:  Store,
		})
		if err != nil {
			t.Fatalf("failed to create header %q: %v", name, err)
		}
		if _, err := io.WriteString(fw, data); err != nil {
			t.Fatalf("failed to write %q: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}

	zu, err := NewUpdater(f)
	if err != nil {
		t.Fatal(err)
	}
	zu.SetComment(newComment)
	for i := range 10 {
		name := fmt.Sprintf("%d.txt", i)
		fw, err := zu.AppendHeader(&FileHeader{
			Name:    name,
			Comment: newComment,
		}, APPEND_MODE_OVERWRITE)
		if err != nil {
			t.Fatalf("failed to replace header %q: %v", name, err)
		}
		if _, err := io.WriteString(fw, newData); err != nil {
			t.Fatalf("failed to replace %q: %v", name, err)
		}
	}
	if err := zu.Close(); err != nil {
		t.Fatal(err)
	}
	currentOffset, err := f.Seek(0, io.SeekCurrent)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("offset after overwrite the directory record: %v\n", currentOffset)

	size, err := f.Seek(0, io.SeekEnd)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("file size: %v\n", size)
	if size != currentOffset {
		// Ensure the directory end offset is at the end of the zip file
		t.Errorf("current offset is not at the end of the zip file\n")
		t.Errorf("expected offset %v, actual %v", size, currentOffset)
		zu.rw.Seek(currentOffset, io.SeekStart)
		b, err := io.ReadAll(f)
		if err != nil {
			t.Fatal(err)
		}
		t.Errorf("REMAINING DATA: %v\n", b)
		t.Errorf("REMAINING DATA string: %v\n", string(b))
		return
	}
	zr, err := NewReader(f, size)
	if err != nil {
		t.Fatalf("failed to create reader %q: %v", f.Name(), err)
	}
	if zr.Comment != newComment {
		t.Fatalf("expected zip commend %q, actual %q", newComment, zr.Comment)
	}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("failed to open file %q: %v", f.Name, err)
		}
		b, err := io.ReadAll(rc)
		if err != nil {
			t.Fatalf("failed to read file %q: %v", f.Name, err)
		}
		if string(b) != newData {
			t.Fatalf("expected file %q data %q, actual %q",
				f.Name, newData, string(b))
		}
		// t.Logf("file %q passed", f.Name)
		rc.Close()
	}
}

func makeExtraBlock(tag uint16, payload []byte) []byte {
	buf := make([]byte, 4+len(payload))
	binary.LittleEndian.PutUint16(buf[0:2], tag)
	binary.LittleEndian.PutUint16(buf[2:4], uint16(len(payload)))
	copy(buf[4:], payload)
	return buf
}

func Test_stripZip64Extra(t *testing.T) {
	out := stripZip64Extra(nil)
	if len(out) != 0 {
		t.Error("expected empty Extra data")
	}

	out = stripZip64Extra([]byte{})
	if len(out) != 0 {
		t.Error("expected empty Extra data")
	}

	extra := []byte{0x01, 0x02}
	out = stripZip64Extra(extra)
	if len(out) != 2 || out[0] != 0x01 || out[1] != 0x02 {
		t.Error("invalid extra data should not be striped")
	}

	extra = makeExtraBlock(zip64ExtraID, []byte{0, 0x0a})
	out = stripZip64Extra(extra)
	if len(out) != 0 {
		t.Error("expected empty Extra data")
	}

	extra = makeExtraBlock(unixExtraID, []byte{0x0a, 0x0a})
	extra = append(extra, makeExtraBlock(zip64ExtraID, []byte{0x00, 0x0a})...)
	extra = append(extra, 0x0a, 0x0b)
	out = stripZip64Extra(extra)

	expected := []byte{
		unixExtraID, 0x00,
		0x02, 0x00,
		0x0a, 0x0a,
		0x0a, 0x0b,
	}
	if len(out) != len(expected) {
		t.Fatalf("invalid striped extra data")
	}
	for i := range out {
		if out[i] != expected[i] {
			t.Errorf("invalid extra[%v]: expected %x, got %x",
				i, expected[i], out[i])
		}
	}
}
