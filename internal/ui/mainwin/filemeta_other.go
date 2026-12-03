//go:build !unix

package mainwin

import "os"

func lookupFileOwnerGroup(_ os.FileInfo) (string, string) {
	return "", ""
}
