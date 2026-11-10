package supervisor

// terminalApplets are the BusyBox applets the shell of a terminal gets,
// as symlinks in /bin of the image vos-terminal. The list only fills /bin
// and is no boundary: busybox-static runs every applet it has by name
// (FEATURE_SH_STANDALONE), as does `busybox <applet>`. The boundary is
// the container: no network but the core, no capabilities, read-only,
// rootless Docker. terminalDeniedApplets must still never appear here, so
// /bin does not advertise them (docs/supervisor.md, "Terminal").
var terminalApplets = []string{
	"sh", "ls", "cat", "less", "more", "grep", "sed", "awk", "head", "tail",
	"wc", "sort", "uniq", "cut", "tr", "env", "date", "clear", "printf",
	"echo", "test", "[", "true", "false", "mkdir", "rm", "cp", "mv", "vi",
	"find", "xargs", "basename", "dirname", "id", "pwd", "sleep", "stty",
	"reset",
}

// terminalDeniedApplets are applets of BusyBox that must not be linked
// into /bin of the terminal: everything that reaches the network, changes
// the user, mounts, changes the root or loads kernel modules. A test
// checks terminalApplets against this list.
var terminalDeniedApplets = []string{
	// network
	"wget", "nc", "netcat", "telnet", "telnetd", "ftpget", "ftpput", "ftpd",
	"tftp", "tftpd", "ping", "ping6", "ip", "ipaddr", "iplink", "iproute",
	"iprule", "iptunnel", "ifconfig", "ifup", "ifdown", "route", "arp",
	"arping", "nslookup", "netstat", "traceroute", "traceroute6", "httpd",
	"ssl_client", "ntpd", "udhcpc", "udhcpc6", "udhcpd", "dnsd", "inetd",
	"sendmail", "popmaildir", "fakeidentd", "nameif", "brctl", "vconfig",
	"tunctl", "dropbear", "ssh", "scp", "dbclient", "rdate", "whois",
	"tcpsvd", "udpsvd", "nbd-client", "ether-wake", "pscan",
	// users and privileges
	"su", "sudo", "login", "passwd", "adduser", "addgroup", "deluser",
	"delgroup", "chpasswd", "setuidgid", "envuidgid", "chroot",
	"switch_root", "pivot_root", "unshare", "nsenter",
	// file systems
	"mount", "umount", "losetup", "mdev", "swapon", "swapoff",
	// kernel modules
	"insmod", "rmmod", "modprobe", "depmod", "lsmod",
}
