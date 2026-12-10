package catalog

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// containerName is what Docker accepts as a container name.
var containerName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,62}$`)

// Validate checks a value against its setting's type. Empty values are
// allowed here; required-ness is checked when the stack is planned.
func Validate(s Setting, v string) error {
	if v == "" {
		return nil
	}
	if len(v) > 4096 {
		return errors.New("too long")
	}
	if s.Key == ContainerNameKey && !containerName.MatchString(v) {
		return errors.New("must be 1–63 letters, digits, '_', '.' or '-', starting with a letter or digit")
	}
	switch s.Type {
	case TypeBool:
		if v != "true" && v != "false" {
			return errors.New("must be true or false")
		}
	case TypeInt:
		if _, err := strconv.Atoi(v); err != nil {
			return errors.New("must be a whole number")
		}
	case TypeEnum:
		if !slices.Contains(s.Options, v) {
			return fmt.Errorf("must be one of %s", strings.Join(s.Options, ", "))
		}
	case TypePath:
		if !path.IsAbs(v) || path.Clean(v) != v {
			return errors.New("must be a clean absolute path, like /data")
		}
		// ":" and "," break bind mounts; "\\" and tabs break /etc/fstab.
		if strings.ContainsAny(v, ":,\\\t") {
			return errors.New(`must not contain ":", ",", "\\" or tabs`)
		}
	case TypeList:
		items := strings.Split(v, ",")
		for i, it := range items {
			if !slices.Contains(s.Options, it) || slices.Contains(items[:i], it) {
				return fmt.Errorf("%q isn't one of the choices, or is listed twice", it)
			}
		}
	case TypeTrackerLimits:
		if _, err := ParseTrackerLimits(v); err != nil {
			return err
		}
	case TypeRelPath:
		if path.IsAbs(v) || path.Clean(v) != v || v == "." || v == ".." || strings.HasPrefix(v, "../") || strings.ContainsAny(v, "\\\t") {
			return errors.New("must be a folder inside the share, like tv or media/tv")
		}
	}
	// Values end up in compose files and single-quoted env files.
	if strings.ContainsAny(v, "\n\r'") {
		return errors.New("must not contain quotes or line breaks")
	}
	return nil
}

func bytesReader(b []byte) io.Reader { return bytes.NewReader(b) }

func cmpString(a, b string) int { return strings.Compare(strings.ToLower(a), strings.ToLower(b)) }
