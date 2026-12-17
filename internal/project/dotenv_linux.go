package project

import (
	"errors"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"

	"fort-hamilton.sppamlitte.us/internal/secrets"
)

// ReadDotenv parses a selected regular dotenv file without following a final symlink.
func ReadDotenv(dir, name string) (secrets.Document, error) {
	if !isDotenvName(name) {
		return nil, errors.New("select an eligible dotenv file in the project directory")
	}
	// O_NONBLOCK makes open safe if the selected path was replaced by a FIFO.
	fd, err := unix.Open(filepath.Join(dir, name), unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_NOCTTY, 0)
	if err != nil {
		return nil, errors.New("could not open the selected dotenv file")
	}
	file := os.NewFile(uintptr(fd), "dotenv file")
	defer func() { _ = file.Close() }()
	if stat, err := file.Stat(); err != nil || !stat.Mode().IsRegular() {
		return nil, errors.New("the selected dotenv file must be regular")
	}
	return secrets.ParseDotenv(file)
}
