package sandbox

import (
	"fmt"
	"maps"
	"path"
	"slices"
	"syscall"
	"time"
)

const (
	workspaceMount = "/workspace"
	readyLine      = "ready\n"
	waitForCommand = `exec 2>&1; echo ready; c=$(cat); timeout -s KILL "$0" /bin/sh -c "$c"; exit $?`
	timeoutGrace   = 5 * time.Second
)

var seccompArch = map[string]string{"amd64": "SCMP_ARCH_X86_64", "arm64": "SCMP_ARCH_AARCH64"}

var deniedSyscalls = []string{
	"add_key", "bpf", "delete_module", "finit_module", "fsconfig", "fsmount", "fsopen", "fspick",
	"init_module", "io_uring_enter", "io_uring_register", "io_uring_setup", "kexec_file_load",
	"kexec_load", "keyctl", "mount", "mount_setattr", "move_mount", "open_by_handle_at", "open_tree",
	"perf_event_open", "pivot_root", "process_vm_readv", "process_vm_writev", "ptrace", "request_key",
	"setns", "umount2", "unshare", "userfaultfd",
}

type identity struct{ uid, gid int }

func toSpec(cfg Config, id string, hidden secrets, writable bool, who identity, arch string) (ociSpec, error) {
	seccomp, err := toSeccomp(arch)
	if err != nil {
		return ociSpec{}, err
	}
	seconds := int((cfg.Limits.Timeout + timeoutGrace) / time.Second)
	workspace := []string{"rbind", "nosuid", "nodev"}
	if !writable {
		workspace = append(workspace, "rro")
	}
	spec := ociSpec{
		Version: "1.2.0",
		Process: ociProcess{
			Args:            []string{"/bin/sh", "-c", waitForCommand, fmt.Sprint(seconds)},
			Env:             []string{"PATH=/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin", "HOME=/tmp", "LANG=C.UTF-8", "TERM=dumb"},
			Cwd:             workspaceMount,
			Capabilities:    map[string][]string{},
			NoNewPrivileges: true,
		},
		Root:     ociRoot{Path: cfg.Rootfs, Readonly: true},
		Hostname: "leto",
		Mounts: []ociMount{
			{"/proc", "proc", "proc", []string{"nosuid", "nodev", "noexec"}},
			{"/dev", "tmpfs", "tmpfs", []string{"nosuid", "mode=755", "size=64k"}},
			{"/dev/shm", "tmpfs", "tmpfs", []string{"nosuid", "nodev", "noexec", "size=64m"}},
			{"/tmp", "tmpfs", "tmpfs", []string{"nosuid", "nodev", "size=64m"}},
			{workspaceMount, "bind", cfg.Workspace, workspace},
		},
		Linux: ociLinux{
			UIDMappings:   []ociIDMapping{{0, who.uid, 1}},
			GIDMappings:   []ociIDMapping{{0, who.gid, 1}},
			CgroupsPath:   "user.slice:leto:" + id,
			Seccomp:       seccomp,
			MaskedPaths:   []string{"/proc/kcore", "/proc/keys", "/proc/latency_stats", "/proc/sched_debug", "/proc/timer_list"},
			ReadonlyPaths: []string{"/proc/bus", "/proc/fs", "/proc/irq", "/proc/sys", "/proc/sysrq-trigger"},
		},
	}
	for _, ns := range []string{"user", "pid", "mount", "network", "ipc", "uts", "cgroup"} {
		spec.Linux.Namespaces = append(spec.Linux.Namespaces, ociNamespace{ns})
	}
	for _, name := range slices.Sorted(maps.Keys(hidden)) {
		spec.Linux.MaskedPaths = append(spec.Linux.MaskedPaths, path.Join(workspaceMount, name))
	}
	spec.Linux.Resources.Memory.Limit = cfg.Limits.Memory
	spec.Linux.Resources.Memory.Swap = cfg.Limits.Memory
	spec.Linux.Resources.Pids.Limit = cfg.Limits.Processes
	return spec, nil
}

func toSeccomp(arch string) (ociSeccomp, error) {
	name, ok := seccompArch[arch]
	if !ok {
		return ociSeccomp{}, fmt.Errorf("sandbox: unsupported architecture %s", arch)
	}
	const refuse = "SCMP_ACT_ERRNO"
	return ociSeccomp{
		DefaultAction: "SCMP_ACT_ALLOW",
		Architectures: []string{name},
		Syscalls: []ociSyscall{
			{Names: deniedSyscalls, Action: refuse, ErrnoRet: uint(syscall.EPERM)},
			{Names: []string{"clone3"}, Action: refuse, ErrnoRet: uint(syscall.ENOSYS)},
			{Names: []string{"clone"}, Action: refuse, ErrnoRet: uint(syscall.EPERM), Args: []ociSyscallArg{
				{Index: 0, Value: syscall.CLONE_NEWUSER, ValueTwo: syscall.CLONE_NEWUSER, Op: "SCMP_CMP_MASKED_EQ"},
			}},
		},
	}, nil
}
