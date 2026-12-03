//go:build unix

package mainwin

import (
	"fmt"
	"os"
	"os/user"
	"syscall"
)

func lookupFileOwnerGroup(info os.FileInfo) (owner string, group string) {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return "", ""
	}
	uid := fmt.Sprint(st.Uid)
	gid := fmt.Sprint(st.Gid)
	if u, err := user.LookupId(uid); err == nil && u.Username != "" {
		owner = u.Username
	} else {
		owner = uid
	}
	if g, err := user.LookupGroupId(gid); err == nil && g.Name != "" {
		group = g.Name
	} else {
		group = gid
	}
	return owner, group
}
