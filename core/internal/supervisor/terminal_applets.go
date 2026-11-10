package supervisor

// terminalApplets are the BusyBox applets the shell of a terminal gets,
// as symlinks in /bin of the image vos-terminal. Nothing else of BusyBox
// is reachable by name; terminalDeniedApplets must never appear here
// (docs/supervisor.md, "Terminal").
var terminalApplets = []string{
	"sh", "ls", "cat", "less", "more", "grep", "sed", "awk", "head", "tail",
	"wc", "sort", "uniq", "cut", "tr", "env", "date", "clear", "printf",
	"echo", "test", "[", "true", "false", "mkdir", "rm", "cp", "mv", "vi",
	"find", "xargs", "basename", "dirname", "id", "pwd", "sleep", "stty",
	"reset",
}

// terminalDeniedApplets are applets of BusyBox the terminal must not have:
// everything that reaches the network, changes the user, mounts, changes
// the root or loads kernel modules. A test checks terminalApplets against
// this list.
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
