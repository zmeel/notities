package filetext

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"syscall"
	"time"
)

// Command is the first argument that makes the app read one file and stop.
const Command = "read-file"

const (
	maxMemory = 2 << 30         // bytes of address space; Go claims much more than it uses
	maxOutput = 64 << 20        // bytes
	timeout   = 2 * time.Minute // for one file
)

// Serve is the other side of Read: it reads the file on standard input, with
// the name in args, and writes the pages to out.
func Serve(args []string, out io.Writer) error {
	limit := syscall.Rlimit{Cur: maxMemory, Max: maxMemory}
	if err := syscall.Setrlimit(syscall.RLIMIT_AS, &limit); err != nil {
		return fmt.Errorf("limit the memory: %w", err)
	}
	if len(args) != 1 || !CanRead(args[0]) {
		return errors.New("no reader for this file")
	}
	info, err := os.Stdin.Stat()
	if err != nil {
		return fmt.Errorf("look at the file: %w", err)
	}
	pages, err := readerFor(args[0])(os.Stdin, info.Size())
	if err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(pages)
}

// Read returns the text of a file. The process that does it gets one
// processor, and none of the passwords in the environment.
func Read(ctx context.Context, file *os.File, filename string) ([]Page, error) {
	program, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("find the program: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, program, Command, filename)
	cmd.Stdin, cmd.Env = file, []string{"GOMAXPROCS=1"}
	return run(cmd)
}

func run(cmd *exec.Cmd) ([]Page, error) {
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("read a file: %w", err)
	}
	var problem firstPart
	cmd.Stderr = &problem
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start reading a file: %w", err)
	}
	var pages []Page
	decodeErr := json.NewDecoder(io.LimitReader(out, maxOutput)).Decode(&pages)
	_, _ = io.Copy(io.Discard, out) // or it would wait for ever to write the rest
	if err := errors.Join(cmd.Wait(), decodeErr); err != nil {
		return nil, fmt.Errorf("read a file: %w: %s", err, problem)
	}
	return pages, nil
}

// firstPart keeps the start of what is written to it.
type firstPart []byte

func (p *firstPart) Write(data []byte) (int, error) {
	const room = 200
	*p = append(*p, data[:min(len(data), max(0, room-len(*p)))]...)
	return len(data), nil
}
