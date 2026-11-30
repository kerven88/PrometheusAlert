package monitorconfig

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

const maxMonitorConfigSize = 1 << 20

var monitorConfigName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,122}\.ya?ml$`)

func readMonitorConfig(path string) ([]byte, os.FileMode, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, 0600, err
	}
	if !info.Mode().IsRegular() || info.Size() > maxMonitorConfigSize {
		return nil, 0, fmt.Errorf("invalid configuration file")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, 0, err
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return nil, 0, fmt.Errorf("configuration file changed while opening")
	}
	data, err := io.ReadAll(io.LimitReader(file, maxMonitorConfigSize+1))
	if len(data) > maxMonitorConfigSize {
		return nil, 0, fmt.Errorf("configuration file too large")
	}
	return data, info.Mode().Perm(), err
}

func validMonitorYAML(content []byte) bool {
	if len(content) == 0 || len(content) > maxMonitorConfigSize {
		return false
	}
	decoder := yaml.NewDecoder(strings.NewReader(string(content)))
	var document map[string]interface{}
	return decoder.Decode(&document) == nil && document != nil && decoder.Decode(&document) == io.EOF
}

func writeMonitorConfig(path string, content []byte, mode os.FileMode, exists bool) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".config-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, err = file.Write(content)
	if err == nil {
		err = file.Chmod(mode)
	}
	if err == nil {
		err = file.Sync()
	}
	closeErr := file.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if exists {
		return os.Rename(file.Name(), path)
	}
	return os.Link(file.Name(), path)
}
