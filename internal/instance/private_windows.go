package instance

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

var (
	advapi32        = syscall.NewLazyDLL("advapi32.dll")
	convertSDDL     = advapi32.NewProc("ConvertStringSecurityDescriptorToSecurityDescriptorW")
	getSecurityInfo = advapi32.NewProc("GetSecurityInfo")
	isValidACL      = advapi32.NewProc("IsValidAcl")
	getACE          = advapi32.NewProc("GetAce")
	kernel32        = syscall.NewLazyDLL("kernel32.dll")
	getDriveType    = kernel32.NewProc("GetDriveTypeW")
	getVolumeInfo   = kernel32.NewProc("GetVolumeInformationW")
)

func currentUserSID() (string, error) {
	token, err := syscall.OpenCurrentProcessToken()
	if err != nil {
		return "", err
	}
	defer token.Close()
	user, err := token.GetTokenUser()
	if err != nil {
		return "", err
	}
	return user.User.Sid.String()
}

// 仅接受可信父目录下的本地绝对路径。逐级拒绝重解析点（包括卷挂载点），
// 不把无持久 ACL 的文件系统上成功的 CreateDirectory 当成安全创建。
func privateWindowsPath(path string) (*uint16, error) {
	if len(path) <= 3 || !filepath.IsAbs(path) || len(filepath.VolumeName(path)) != 2 ||
		filepath.Clean(path) != path || !filepath.IsLocal(path[3:]) {
		return nil, errors.New("需要规范的本地目录绝对路径")
	}
	// LazyProc.Call 在入口不存在时会 panic，创建之前先确认核验所需的 API。
	for _, proc := range []*syscall.LazyProc{getDriveType, getVolumeInfo, convertSDDL, getSecurityInfo, isValidACL, getACE} {
		if err := proc.Find(); err != nil {
			return nil, err
		}
	}
	root, err := syscall.UTF16PtrFromString(path[:3])
	if err != nil {
		return nil, err
	}
	const driveFixed, persistentACLs = 3, 0x8
	if drive, _, _ := getDriveType.Call(uintptr(unsafe.Pointer(root))); drive != driveFixed {
		return nil, errors.New("需要本地固定磁盘")
	}
	var flags uint32
	ok, _, err := getVolumeInfo.Call(uintptr(unsafe.Pointer(root)), 0, 0, 0, 0, uintptr(unsafe.Pointer(&flags)), 0, 0)
	if ok == 0 {
		return nil, err
	}
	if flags&persistentACLs == 0 {
		return nil, errors.New("卷不支持持久 ACL")
	}
	prefix := path[:3]
	for part := range strings.SplitSeq(path[3:], `\`) {
		if strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") {
			return nil, errors.New("目录名不能以点或空格结尾")
		}
		prefix = filepath.Join(prefix, part)
		p, err := syscall.UTF16PtrFromString(prefix)
		if err != nil || prefix == path {
			return p, err
		}
		attrs, err := syscall.GetFileAttributes(p)
		if err != nil {
			return nil, err
		}
		if attrs&(syscall.FILE_ATTRIBUTE_DIRECTORY|syscall.FILE_ATTRIBUTE_REPARSE_POINT) != syscall.FILE_ATTRIBUTE_DIRECTORY {
			return nil, errors.New("父路径不是普通目录")
		}
	}
	return nil, errors.New("无法确认目录路径")
}

// PrivateDir 只读核验，不修复已有目录的所有者或 ACL。
func PrivateDir(path string) error { return windowsPrivateDir(path, false) }

// CreatePrivate 只创建最后一级。复核失败时保留现场，不按路径删除。
func CreatePrivate(path string) error { return windowsPrivateDir(path, true) }

func windowsPrivateDir(path string, create bool) error {
	p, err := privateWindowsPath(path)
	if err != nil {
		return fmt.Errorf("检查私有目录路径 %s：%w", path, err)
	}
	user, err := currentUserSID()
	if err != nil {
		return err
	}
	if create {
		// P 阻止父 ACL 混入，OI/CI 让文件和子目录继承。
		if err := mkdirSDDL(p, "O:"+user+"D:P(A;OICI;FA;;;"+user+")"); err != nil {
			return fmt.Errorf("创建私有目录 %s：%w", path, err)
		}
	}
	if err := checkWindowsDir(p, user); err != nil {
		return fmt.Errorf("核验私有目录 %s：%w", path, err)
	}
	return nil
}

func mkdirSDDL(path *uint16, sddl string) error {
	text, err := syscall.UTF16PtrFromString(sddl)
	if err != nil {
		return err
	}
	var sa syscall.SecurityAttributes
	sa.Length = uint32(unsafe.Sizeof(sa))
	ok, _, err := convertSDDL.Call(uintptr(unsafe.Pointer(text)), 1, uintptr(unsafe.Pointer(&sa.SecurityDescriptor)), 0)
	if ok == 0 {
		return err
	}
	if sa.SecurityDescriptor == 0 {
		return errors.New("缺少安全描述符")
	}
	defer syscall.LocalFree(syscall.Handle(sa.SecurityDescriptor))
	return syscall.CreateDirectory(path, &sa)
}

// Win32 ACL 和 ACCESS_ALLOWED_ACE 的固定头；SID 的子授权数组紧随其后。
type winACL struct {
	revision, reserved byte
	size, count, spare uint16
}

type winAllowACE struct {
	kind, flags byte
	size        uint16
	mask        uint32
	sid         [8]byte
}

// 属性、所有者和 DACL 从同一个不跟随重解析点的句柄读取。
func checkWindowsDir(path *uint16, user string) error {
	const readControl, readAttributes = 0x20000, 0x80
	h, err := syscall.CreateFile(path, readControl|readAttributes, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE,
		nil, syscall.OPEN_EXISTING, syscall.FILE_FLAG_BACKUP_SEMANTICS|syscall.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return err
	}
	defer syscall.CloseHandle(h)
	var info syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(h, &info); err != nil {
		return err
	}
	if info.FileAttributes&(syscall.FILE_ATTRIBUTE_DIRECTORY|syscall.FILE_ATTRIBUTE_REPARSE_POINT) != syscall.FILE_ATTRIBUTE_DIRECTORY {
		return errors.New("需要普通目录，拒绝文件或重解析点")
	}
	const fileObject, ownerInfo, daclInfo = 1, 1, 4
	var owner *syscall.SID
	var acl *winACL
	var sd syscall.Handle
	status, _, _ := getSecurityInfo.Call(uintptr(h), fileObject, ownerInfo|daclInfo,
		uintptr(unsafe.Pointer(&owner)), 0, uintptr(unsafe.Pointer(&acl)), 0, uintptr(unsafe.Pointer(&sd)))
	if status != 0 {
		return syscall.Errno(status)
	}
	if sd == 0 {
		return errors.New("缺少安全描述符")
	}
	defer syscall.LocalFree(sd)
	if owner == nil {
		return errors.New("缺少所有者")
	}
	sid, err := owner.String()
	if err != nil {
		return err
	}
	if sid != user {
		return errors.New("目录不属于当前用户")
	}
	return checkPrivateACL(acl, user)
}

func checkPrivateACL(acl *winACL, user string) error {
	if acl == nil {
		return errors.New("缺少 DACL")
	}
	if valid, _, _ := isValidACL.Call(uintptr(unsafe.Pointer(acl))); valid == 0 || acl.count == 0 {
		return errors.New("无效或空 DACL")
	}
	const allow, fullAccess = 0, 0x1f01ff
	const inheritBoth, inherited, knownFlags = 0x03, 0x10, 0x1f
	const system, admins = "S-1-5-18", "S-1-5-32-544"
	ownerAccess := false
	for i := range acl.count {
		var ace *winAllowACE
		ok, _, err := getACE.Call(uintptr(unsafe.Pointer(acl)), uintptr(i), uintptr(unsafe.Pointer(&ace)))
		if ok == 0 {
			return err
		}
		// 不推算拒绝、条件或对象 ACE 的实际效果，也不忽略仅对子项生效的授权。
		if ace == nil || ace.kind != allow || ace.flags&^knownFlags != 0 ||
			ace.size < 16 || ace.size != 16+4*uint16(ace.sid[1]) {
			return errors.New("无法确认 DACL 条目")
		}
		sid, err := (*syscall.SID)(unsafe.Pointer(&ace.sid)).String()
		if err != nil {
			return err
		}
		if sid != user && sid != system && sid != admins {
			return errors.New("目录授权给了其他用户或组")
		}
		if sid == user && ace.mask == fullAccess && ace.flags&^inherited == inheritBoth {
			ownerAccess = true
		}
	}
	if !ownerAccess {
		return errors.New("当前用户缺少可继承的完全控制权限")
	}
	return nil
}
