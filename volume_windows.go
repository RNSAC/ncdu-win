package main

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"unicode"
	"unsafe"

	"golang.org/x/sys/windows"
)

type volume struct {
	path, base  string
	total, free int64
}

func localPath(arg string) (string, error) {
	const message = "indica uma pasta local, por exemplo C:\\"
	arg = filepath.FromSlash(arg)
	if arg == "" || strings.HasPrefix(arg, "\\") || strings.IndexFunc(arg, unicode.IsControl) >= 0 ||
		strings.ContainsAny(arg, "*?\"<>|") {
		return "", errors.New(message)
	}
	if len(arg) > 1 && arg[1] == ':' {
		if len(arg) < 3 || arg[2] != '\\' || strings.Contains(arg[2:], ":") {
			return "", errors.New(message)
		}
	} else if strings.ContainsRune(arg, ':') {
		return "", errors.New(message)
	}
	path, err := filepath.Abs(arg)
	if err != nil || len(path) < 3 || path[1:3] != ":\\" || !((path[0] >= 'A' && path[0] <= 'Z') || (path[0] >= 'a' && path[0] <= 'z')) {
		return "", errors.New(message)
	}
	for _, s := range strings.Split(path[3:], "\\") {
		if strings.HasSuffix(s, ".") || strings.HasSuffix(s, " ") || strings.ContainsRune(s, ':') {
			return "", errors.New(message)
		}
	}
	return strings.ToUpper(path[:1]) + path[1:], nil
}

// Bind traversal to a physical local volume. A drive mapped to a network
// redirector or a SUBST path must not cause a network lookup during the scan.
func openVolume(arg string) (*volume, error) {
	path, err := localPath(arg)
	if err != nil {
		return nil, err
	}
	drive, _ := windows.UTF16PtrFromString(path[:2])
	root, _ := windows.UTF16PtrFromString(path[:3])
	var targets [2048]uint16
	_, err = windows.QueryDosDevice(drive, &targets[0], uint32(len(targets)))
	if err != nil {
		return nil, fmt.Errorf("unidade indisponível (%w)", err)
	}
	name := windows.UTF16ToString(targets[:])
	num, ok := strings.CutPrefix(name, "\\Device\\HarddiskVolume")
	if !ok || num == "" || strings.Trim(num, "0123456789") != "" || windows.GetDriveType(root) != windows.DRIVE_FIXED {
		return nil, errors.New("escolhe um disco local fixo")
	}
	var fs [64]uint16
	if err := windows.GetVolumeInformation(root, nil, 0, nil, nil, nil, &fs[0], uint32(len(fs))); err != nil {
		return nil, fmt.Errorf("não foi possível identificar o sistema de ficheiros (%w)", err)
	}
	if windows.UTF16ToString(fs[:]) != "NTFS" {
		return nil, errors.New("esta versão requer uma unidade NTFS")
	}
	v := &volume{path: path, base: name + path[2:]}
	v.refresh()
	return v, nil
}

func (v *volume) refresh() {
	root, _ := windows.UTF16PtrFromString(v.path[:3])
	var total, free uint64
	if err := windows.GetDiskFreeSpaceEx(root, nil, &total, &free); err == nil && total >= free {
		v.total, v.free = int64(total), int64(free)
	}
}

const ignoreAttributes = windows.FILE_ATTRIBUTE_REPARSE_POINT | windows.FILE_ATTRIBUTE_OFFLINE |
	windows.FILE_ATTRIBUTE_RECALL_ON_OPEN | windows.FILE_ATTRIBUTE_RECALL_ON_DATA_ACCESS | windows.FILE_ATTRIBUTE_DEVICE

func (v *volume) openDir(relative string) (windows.Handle, error) {
	path := v.base
	if relative != "" {
		path = strings.TrimSuffix(path, "\\") + "\\" + relative
	}
	name, err := windows.NewNTUnicodeString(path)
	if err != nil {
		return 0, fmt.Errorf("caminho inválido (%w)", err)
	}
	// The kernel rejects reparses in any component, including one swapped
	// between enumerating the parent and opening this directory.
	obj := windows.OBJECT_ATTRIBUTES{ObjectName: name, Attributes: windows.OBJ_DONT_REPARSE}
	obj.Length = uint32(unsafe.Sizeof(obj))
	var h windows.Handle
	err = windows.NtCreateFile(&h, windows.FILE_LIST_DIRECTORY|windows.FILE_READ_ATTRIBUTES|windows.SYNCHRONIZE, &obj,
		&windows.IO_STATUS_BLOCK{}, nil, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		windows.FILE_OPEN, windows.FILE_DIRECTORY_FILE|windows.FILE_SYNCHRONOUS_IO_NONALERT, 0, 0)
	if err != nil {
		switch err {
		case windows.STATUS_REPARSE_POINT_ENCOUNTERED:
			return 0, errors.New("o caminho atravessa uma ligação ou outro ponto de reanálise")
		case windows.STATUS_ACCESS_DENIED:
			return 0, errors.New("acesso à pasta recusado pelo Windows")
		case windows.STATUS_NOT_A_DIRECTORY, windows.STATUS_OBJECT_NAME_NOT_FOUND, windows.STATUS_OBJECT_PATH_NOT_FOUND:
			return 0, errors.New("pasta inexistente ou inválida")
		}
		return 0, fmt.Errorf("não foi possível abrir a pasta (%w)", err)
	}
	return h, nil
}

type dirBatch struct {
	buf  [64 * 1024]byte
	name [255]uint16
}

var batches = sync.Pool{New: func() any { return new(dirBatch) }}

func (v *volume) list(ctx context.Context, relative string, emit func(string, bool, int64, int64, uint64, bool)) error {
	h, err := v.openDir(relative)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h)
	if relative == "" {
		var info windows.ByHandleFileInformation
		if err := windows.GetFileInformationByHandle(h, &info); err != nil {
			return err
		}
		if info.FileAttributes&ignoreAttributes != 0 {
			return errors.New("pasta offline ou ligação ignorada")
		}
	}
	b := batches.Get().(*dirBatch)
	defer batches.Put(b)
	class := uint32(windows.FileIdBothDirectoryRestartInfo)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		err := windows.GetFileInformationByHandleEx(h, class, &b.buf[0], uint32(len(b.buf)))
		if err == windows.ERROR_NO_MORE_FILES || (class == windows.FileIdBothDirectoryRestartInfo && err == windows.ERROR_FILE_NOT_FOUND) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("leitura (%w)", err)
		}
		if err := b.parse(b.buf[:], emit); err != nil {
			return err
		}
		class = windows.FileIdBothDirectoryInfo
	}
}

var badRecord = errors.New("entrada NTFS inválida")

// FILE_ID_BOTH_DIR_INFO records. FileName starts at offset 104 and its
// length is reported in bytes. Check all variable bounds before decoding.
func (b *dirBatch) parse(data []byte, emit func(string, bool, int64, int64, uint64, bool)) error {
	const header = 104
	le := binary.LittleEndian
	for {
		if len(data) < header {
			return badRecord
		}
		next := int(le.Uint32(data))
		n := int(le.Uint32(data[60:]))
		if n == 0 || n%2 != 0 || n > len(b.name)*2 || header+n > len(data) ||
			(next != 0 && (next < header+n || next%8 != 0 || next > len(data)-header)) {
			return badRecord
		}
		for i := 0; i < n/2; i++ {
			c := le.Uint16(data[header+2*i:])
			if c == 0 || c == '\\' || c == '/' || c == ':' {
				return badRecord
			}
			b.name[i] = c
		}
		if !(b.name[0] == '.' && (n == 2 || n == 4 && b.name[1] == '.')) {
			attrs := le.Uint32(data[56:])
			size := int64(le.Uint64(data[40:]))
			disk := int64(le.Uint64(data[48:]))
			id := le.Uint64(data[96:])
			isDir := attrs&windows.FILE_ATTRIBUTE_DIRECTORY != 0
			skip := attrs&ignoreAttributes != 0 || size < 0 || disk < 0
			name := windows.UTF16ToString(b.name[:n/2])
			// A lossy UTF-16 conversion could resolve a different directory.
			if isDir && strings.ContainsRune(name, unicode.ReplacementChar) {
				roundtrip, err := windows.UTF16FromString(name)
				if err != nil || len(roundtrip) != n/2+1 {
					skip = true
				} else {
					for i, c := range b.name[:n/2] {
						if c != roundtrip[i] {
							skip = true
							break
						}
					}
				}
			}
			emit(name, isDir, disk, size, id, skip)
		}
		if next == 0 {
			return nil
		}
		data = data[next:]
	}
}
