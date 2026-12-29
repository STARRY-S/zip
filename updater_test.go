package zip

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type testZipEntry struct {
	name     string
	data     string
	method   uint16
	modified time.Time
	extra    []byte
	comment  string
}

func createTestZip(f *os.File, comment string, entries ...testZipEntry) error {
	zw := NewWriter(f)
	if err := zw.SetComment(comment); err != nil {
		return err
	}

	for _, e := range entries {
		fh := &FileHeader{
			Name:     e.name,
			Method:   e.method,
			Modified: e.modified,
			Extra:    e.extra,
			Comment:  e.comment,
		}
		fw, err := zw.CreateHeader(fh)
		if err != nil {
			return err
		}
		if !strings.HasSuffix(e.name, "/") {
			if _, err := io.WriteString(fw, e.data); err != nil {
				return err
			}
		}
	}
	if err := zw.Close(); err != nil {
		return err
	}

	return nil
}

func assertZipFiles(
	f *os.File,
	expectedComment string,
	expectedFiles map[string]string,
) (*Reader, error) {
	size, err := f.Seek(0, io.SeekEnd)
	if err != nil {
		return nil, fmt.Errorf("seek: %w", err)
	}

	r, err := NewReader(f, size)
	if err != nil {
		return nil, fmt.Errorf("new reader: %w", err)
	}
	if r.Comment != expectedComment {
		return nil, fmt.Errorf("comment expected: %q, actual %q",
			expectedComment, r.Comment)
	}
	if len(r.File) != len(expectedFiles) {
		return nil, fmt.Errorf("expected file count %v, actual %v",
			len(expectedFiles), len(r.File))
	}
	for _, zf := range r.File {
		expectedData, ok := expectedFiles[zf.Name]
		if !ok {
			return nil, fmt.Errorf("file %q not found in zip", zf.Name)
		}
		rc, err := zf.Open()
		if err != nil {
			return nil, fmt.Errorf("failed to open zip file %q: %w",
				zf.Name, err)
		}
		content, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			return nil, fmt.Errorf("failed to read zip file %q", zf.Name)
		}
		if string(content) != expectedData {
			return nil, fmt.Errorf("zip file %q content mismatch", zf.Name)
		}
	}
	return r, nil
}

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

func TestUpdaterPrefixedZip(t *testing.T) {
	f, err := os.Open("testdata/test-prefix.zip")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	size, err := f.Seek(0, io.SeekEnd)
	if err != nil {
		t.Fatal(err)
	}
	zr, err := NewReader(f, size)
	if err != nil {
		t.Fatal(err)
	}
	existingFile := zr.File[0].Name
	baseOffset := zr.baseOffset
	if baseOffset <= 0 {
		t.Fatal("invalid baseOffset")
	}

	nf, err := os.Create(filepath.Join(os.TempDir(), "test-prefix.zip"))
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(nf.Name())
	defer nf.Close()

	if _, err := f.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(nf, f); err != nil {
		t.Fatal(err)
	}

	// Update temporary prefixed zip file
	zu, err := NewUpdater(nf)
	if err != nil {
		t.Fatal(err)
	}
	// Append new file
	w, err := zu.AppendHeader(&FileHeader{
		Name:     "1.txt",
		Comment:  strings.Repeat("x", 100),
		Modified: time.Date(2000, 1, 1, 1, 1, 1, 0, time.UTC),
	}, APPEND_MODE_OVERWRITE)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(w, strings.Repeat("x", 100)); err != nil {
		t.Fatal(err)
	}

	// Replace existing file
	w, err = zu.AppendHeader(&FileHeader{
		Name:     existingFile,
		Comment:  strings.Repeat("b", 100),
		Modified: time.Date(2000, 1, 1, 1, 1, 1, 0, time.UTC),
	}, APPEND_MODE_OVERWRITE)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(w, strings.Repeat("b", 100)); err != nil {
		t.Fatal(err)
	}
	if err := zu.Close(); err != nil {
		t.Fatal(err)
	}

	expectedFiles := map[string]string{}
	for i, f := range zr.File {
		if i == 0 {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(rc)
		if err != nil {
			t.Fatal(err)
		}
		expectedFiles[f.Name] = string(b)
		rc.Close()
	}
	expectedFiles[existingFile] = strings.Repeat("b", 100)
	expectedFiles["1.txt"] = strings.Repeat("x", 100)
	if _, err := assertZipFiles(nf, zr.Comment, expectedFiles); err != nil {
		t.Fatal(err)
	}

	expectedPrefixBuffer := make([]byte, baseOffset)
	actualPrefixBuffer := make([]byte, baseOffset)

	if _, err := f.ReadAt(expectedPrefixBuffer, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := nf.ReadAt(actualPrefixBuffer, 0); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(expectedPrefixBuffer, actualPrefixBuffer) {
		t.Fatal("prefix data mismatch")
	}
}

func TestUpdaterPreserveExtra(t *testing.T) {
	f, err := os.Create(filepath.Join(os.TempDir(), "test.zip"))
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(f.Name())
	defer f.Close()

	if err := createTestZip(f, "test comment", []testZipEntry{
		{
			name: "a.txt",
			data: strings.Repeat("a", 100),
		},
		{
			name:     "b.txt",
			modified: time.Date(2000, 12, 31, 12, 34, 55, 0, time.UTC),
			extra:    makeExtraBlock(0x9999, []byte("custom extra")),
			data:     strings.Repeat("b", 100),
		},
	}...); err != nil {
		t.Fatal(err)
	}

	zu, err := NewUpdater(f)
	if err != nil {
		t.Fatal(err)
	}
	aw, err := zu.AppendHeader(&FileHeader{
		Name: "a.txt",
	}, APPEND_MODE_OVERWRITE)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := io.WriteString(aw, "aaa"); err != nil {
		t.Fatal(err)
	}
	if err := zu.Close(); err != nil {
		t.Fatal(err)
	}

	expectedZipFiles := map[string]string{
		"a.txt": "aaa",
		"b.txt": strings.Repeat("b", 100),
	}
	zr, err := assertZipFiles(f, "test comment", expectedZipFiles)
	if err != nil {
		t.Fatal(err)
	}

	if len(zr.File) != 2 {
		t.Fatal("updated zip should have 2 files")
	}
	bf := zr.File[0]
	if !bf.Modified.Equal(time.Date(2000, 12, 31, 12, 34, 55, 0, time.UTC)) {
		t.Fatal("updated zip file extra filed time damaged")
	}
	if !bytes.Contains(bf.Extra, makeExtraBlock(0x9999, []byte("custom extra"))) {
		t.Fatal("updated zip file extra field custom data damaged")
	}

	// Re-open zip file with updater
	zu, err = NewUpdater(f)
	if err != nil {
		t.Fatal(err)
	}
	zu.SetComment("hello world")
	if err := zu.Close(); err != nil {
		t.Fatal(err)
	}

	zr, err = assertZipFiles(f, "hello world", expectedZipFiles)
	if err != nil {
		t.Fatal(err)
	}
	// Ensure updater close will not change extra field
	if !bytes.Equal(zr.File[0].Extra, bf.Extra) {
		t.Fatal("updater re-close makes extra field mismatch")
	}
}

func TestUpdaterTruncate(t *testing.T) {
	run := func(t *testing.T, wrap func(*os.File) io.ReadWriteSeeker, truncate bool) {
		f, err := os.Create(filepath.Join(t.TempDir(), "test.zip"))
		if err != nil {
			t.Fatal(err)
		}
		defer os.Remove(f.Name())
		defer f.Close()

		if err := createTestZip(f, "old comment",
			testZipEntry{name: "a.txt", method: Store, data: strings.Repeat("a", 1<<20)}, // 1MB
			testZipEntry{name: "b.txt", method: Store, data: "bbb"},
		); err != nil {
			t.Fatal(err)
		}
		origSize, err := f.Seek(0, io.SeekEnd)
		if err != nil {
			t.Fatal(err)
		}

		zu, err := NewUpdater(wrap(f))
		if err != nil {
			t.Fatal(err)
		}
		w, err := zu.AppendHeader(&FileHeader{Name: "a.txt", Method: Store}, APPEND_MODE_OVERWRITE)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, "aaa"); err != nil {
			t.Fatal(err)
		}
		w, err = zu.AppendHeader(&FileHeader{Name: "c.txt", Method: Store}, APPEND_MODE_OVERWRITE)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, "ccc"); err != nil {
			t.Fatal(err)
		}
		if err := zu.Close(); err != nil {
			t.Fatal(err)
		}

		curPos, err := f.Seek(0, io.SeekCurrent)
		if err != nil {
			t.Fatal(err)
		}

		expected := map[string]string{"a.txt": "aaa", "b.txt": "bbb", "c.txt": "ccc"}
		zr, err := assertZipFiles(f, "old comment", expected)
		if err != nil {
			t.Fatal(err)
		}

		for _, zf := range zr.File {
			off, err := zf.DataOffset()
			if err != nil {
				t.Fatal(err)
			}
			if off > 4096 {
				t.Fatalf("file data offset %v too large", off)
			}
		}

		newSize, err := f.Seek(0, io.SeekEnd)
		if err != nil {
			t.Fatal(err)
		}
		if newSize != curPos {
			t.Fatal("should write at file end pos")
		}
		if truncate {
			if newSize >= 4096 {
				t.Fatalf("expected truncated size < 4096, got %d, orig %d",
					newSize, origSize)
			}
		} else {
			if newSize != origSize {
				t.Fatalf("expected non-truncatable size %v, got %v", origSize, newSize)
			}
		}
	}

	t.Run("truncatable", func(t *testing.T) {
		run(t, func(f *os.File) io.ReadWriteSeeker { return f }, true)
	})
	t.Run("non-truncatable", func(t *testing.T) {
		run(t, func(f *os.File) io.ReadWriteSeeker { return &sectionReaderWriter{f} }, false)
	})
}

func TestUpdaterAppendHeaderValidation(t *testing.T) {
	f, err := os.Create(filepath.Join(t.TempDir(), "test.zip"))
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(f.Name())
	defer f.Close()

	if err := createTestZip(f, "comment",
		testZipEntry{name: "a.txt", data: "orig-a"},
		testZipEntry{name: "b.txt", data: "orig-b"},
	); err != nil {
		t.Fatal(err)
	}

	zu, err := NewUpdater(f)
	if err != nil {
		t.Fatal(err)
	}

	invalidCases := []struct {
		name string
		fh   *FileHeader
		want error
	}{
		{
			name: "invalid method",
			fh:   &FileHeader{Name: "a.txt", Method: 999},
			want: ErrAlgorithm,
		},
		{
			name: "long name",
			fh:   &FileHeader{Name: strings.Repeat("a", uint16max+1)},
			want: errLongName,
		},
		{
			name: "long extra after modified timestamp",
			fh: &FileHeader{
				Name:     "a.txt",
				Modified: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC),
				Extra:    make([]byte, uint16max-4), // +9 bytes > uint16max
			},
			want: errLongExtra,
		},
		{
			name: "long comment",
			fh:   &FileHeader{Name: "a.txt", Comment: strings.Repeat("c", uint16max+1)},
			want: errLongComment,
		},
	}

	for _, tc := range invalidCases {
		if _, err := zu.AppendHeader(tc.fh, APPEND_MODE_OVERWRITE); err == nil {
			t.Fatalf("%v: expected error, got nil", tc.name)
		} else if !errors.Is(err, tc.want) {
			t.Fatalf("%v: expected %v, got %v", tc.name, tc.want, err)
		}
	}

	if err := zu.Close(); err != nil {
		t.Fatal(err)
	}

	if err := zu.SetComment("after close"); !errors.Is(err, errAlreadyClosed) {
		t.Fatal("expect errAlreadyClosed")
	}

	// Append after Close must fail and should not corrupt the archive.
	if _, err := zu.AppendHeader(&FileHeader{
		Name: "a.txt",
	}, APPEND_MODE_OVERWRITE); err == nil {
		t.Fatal("expected error when appending after Close")
	}

	if _, err := assertZipFiles(f, "comment", map[string]string{
		"a.txt": "orig-a",
		"b.txt": "orig-b",
	}); err != nil {
		t.Fatal(err)
	}
}

func TestUpdaterOverwriteDuplicates(t *testing.T) {
	f, err := os.Create(filepath.Join(t.TempDir(), "test.zip"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	if err := createTestZip(f, "",
		testZipEntry{name: "dup.txt", data: "v1"},
		testZipEntry{name: "keep.txt", data: "keep-data"},
		testZipEntry{name: "dup.txt", data: "v2"},
	); err != nil {
		t.Fatal(err)
	}

	// Append a 3rd duplicate via APPEND_MODE_KEEP_ORIGINAL
	zu, err := NewUpdater(f)
	if err != nil {
		t.Fatal(err)
	}

	w, err := zu.AppendHeader(&FileHeader{Name: "dup.txt"}, APPEND_MODE_KEEP_ORIGINAL)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(w, "v3"); err != nil {
		t.Fatal(err)
	}
	if err := zu.Close(); err != nil {
		t.Fatal(err)
	}

	// Overwrite should remove all 3 previous dup.txt entries
	zu, err = NewUpdater(f)
	if err != nil {
		t.Fatal(err)
	}
	w, err = zu.AppendHeader(&FileHeader{Name: "dup.txt"}, APPEND_MODE_OVERWRITE)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(w, "final"); err != nil {
		t.Fatal(err)
	}
	if err := zu.Close(); err != nil {
		t.Fatal(err)
	}

	if _, err := assertZipFiles(f, "", map[string]string{
		"dup.txt":  "final",
		"keep.txt": "keep-data",
	}); err != nil {
		t.Fatal(err)
	}
}

type shortReadWriteSeeker struct {
	rws io.ReadWriteSeeker
}

func (s *shortReadWriteSeeker) Read(p []byte) (int, error) {
	if len(p) > 7 {
		p = p[:7]
	}
	// Only read 7 bytes each time
	return s.rws.Read(p)
}

func (s *shortReadWriteSeeker) Write(p []byte) (int, error) {
	return s.rws.Write(p)
}

func (s *shortReadWriteSeeker) Seek(offset int64, whence int) (int64, error) {
	return s.rws.Seek(offset, whence)
}

func TestUpdaterShortRead(t *testing.T) {
	f, err := os.Create(filepath.Join(t.TempDir(), "test.zip"))
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(f.Name())
	defer f.Close()

	if err := createTestZip(f, "short read comment",
		testZipEntry{name: "a.txt", method: Store, data: strings.Repeat("a", 200)},
		testZipEntry{name: "b.txt", method: Store, data: strings.Repeat("b", 150)},
	); err != nil {
		t.Fatal(err)
	}

	zu, err := NewUpdater(&shortReadWriteSeeker{rws: f})
	if err != nil {
		t.Fatal(err)
	}
	w, err := zu.AppendHeader(&FileHeader{Name: "a.txt", Method: Store}, APPEND_MODE_OVERWRITE)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(w, "short"); err != nil {
		t.Fatal(err)
	}
	if err := zu.Close(); err != nil {
		t.Fatal(err)
	}

	if _, err := assertZipFiles(f, "short read comment", map[string]string{
		"a.txt": "short",
		"b.txt": strings.Repeat("b", 150),
	}); err != nil {
		t.Fatal(err)
	}
}

func TestUpdaterRegisterCompressor(t *testing.T) {
	f, err := os.Create(filepath.Join(t.TempDir(), "test.zip"))
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(f.Name())
	defer f.Close()

	if err := createTestZip(f, "", testZipEntry{name: "a.txt", data: "aaa"}); err != nil {
		t.Fatal(err)
	}

	const customMethod uint16 = 999
	called := false
	zu, err := NewUpdater(f)
	if err != nil {
		t.Fatal(err)
	}
	zu.RegisterCompressor(customMethod, func(w io.Writer) (io.WriteCloser, error) {
		called = true
		return &nopCloser{w}, nil
	})
	w, err := zu.AppendHeader(&FileHeader{Name: "custom.txt", Method: customMethod}, APPEND_MODE_OVERWRITE)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(w, "custom data"); err != nil {
		t.Fatal(err)
	}
	if err := zu.Close(); err != nil {
		t.Fatal(err)
	}
	if !called {
		t.Fatal("custom compressor not called")
	}

	size, err := f.Seek(0, io.SeekEnd)
	if err != nil {
		t.Fatal(err)
	}
	zr, err := NewReader(f, size)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	zr.RegisterDecompressor(customMethod, io.NopCloser)
	for _, zf := range zr.File {
		if zf.Name != "custom.txt" {
			continue
		}
		if found {
			t.Fatal("found duplicate file")
		}
		found = true
		rc, err := zf.Open()
		if err != nil {
			t.Fatal(err)
		}
		got, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != "custom data" {
			t.Fatalf("unexpected file data: %v", string(got))
		}
	}
	if !found {
		t.Fatal("custom.txt not found in zip file")
	}
}

func TestUpdaterInsecurePath(t *testing.T) {
	f, err := os.Create(filepath.Join(t.TempDir(), "test.zip"))
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(f.Name())
	defer f.Close()

	if err := createTestZip(f, "", testZipEntry{name: "../evil.txt", data: "x"}); err != nil {
		t.Fatal(err)
	}

	// Default: no ErrInsecurePath
	if _, err := NewUpdater(f); err != nil {
		t.Fatalf("unexpected error without GODEBUG: %v", err)
	}

	// With multi-value GODEBUG containing zipinsecurepath=0
	t.Setenv("GODEBUG", "http2debug=1,zipinsecurepath=0,foo=bar")
	zu, err := NewUpdater(f)
	if !errors.Is(err, ErrInsecurePath) {
		t.Fatalf("expected ErrInsecurePath, got %v", err)
	}
	if zu == nil {
		t.Fatal("expected non nil updater with ErrInsecurePath")
	}
}
