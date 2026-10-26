package supervisor

import (
	"archive/tar"
	"context"
	"crypto/sha256"
	"debug/elf"
	"encoding/hex"
	"fmt"
	"io"
	"log/slog"
	"os"
	"time"
)

// The relay image holds exactly one file: the supervisor's own binary, or
// in development the Linux build --relay-binary names. It is imported from
// that file, never pulled, so the relay adds no other supply chain
// (docs/supervisor.md, "Relay").
const (
	relayRepo = "vos-relay"
	relayBin  = "vos-supervisor"
)

// relayBuildHint tells how to get a relay binary on a system that is not
// Linux (Docker Desktop on Windows or macOS).
const relayBuildHint = "For development with Docker Desktop: GOOS=linux CGO_ENABLED=0 go build -o vos-supervisor-linux ./core/cmd/vos-supervisor, then --relay-binary vos-supervisor-linux --allow-rootful"

// relayBinary is the own binary, checked, with the tag of its image.
type relayBinary struct {
	path string
	// tag is vos-relay:<first 12 hex digits of its SHA-256>.
	tag string
}

// checkRelayBinary finds the binary of the relay, the own one unless
// --relay-binary sets env.Executable, and checks that it can run alone in
// a container: an ELF file without program interpreter (statically
// linked). Anything else is a wrong build (exit 2).
func checkRelayBinary(env Env) (relayBinary, error) {
	exe := env.Executable
	if exe == nil {
		exe = os.Executable
	}
	path, err := exe()
	if err != nil {
		return relayBinary{}, fmt.Errorf("find the own binary for the relay: %w", err)
	}
	f, err := os.Open(path)
	if err != nil {
		return relayBinary{}, fmt.Errorf("open the own binary for the relay: %w", err)
	}
	defer f.Close()
	ef, err := elf.NewFile(f)
	if err != nil {
		return relayBinary{}, usagef("%s is not a Linux (ELF) program, so it cannot run as the relay of a module's surface in a container; modules with ingress need vos-supervisor for Linux. %s", path, relayBuildHint)
	}
	for _, p := range ef.Progs {
		if p.Type == elf.PT_INTERP {
			return relayBinary{}, usagef("%s is linked dynamically, so it cannot run as the relay of a module's surface in a container; build it with CGO_ENABLED=0. %s", path, relayBuildHint)
		}
	}
	h := sha256.New()
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return relayBinary{}, err
	}
	if _, err := io.Copy(h, f); err != nil {
		return relayBinary{}, fmt.Errorf("read the own binary for the relay: %w", err)
	}
	return relayBinary{path: path, tag: relayRepo + ":" + hex.EncodeToString(h.Sum(nil))[:12]}, nil
}

// relayImage returns the image ID of b's image, importing it first unless
// it exists already.
func relayImage(ctx context.Context, d Docker, b relayBinary, log *slog.Logger) (string, error) {
	if img, err := d.ImageInspect(ctx, b.tag); err == nil && digestPattern.MatchString(img.ID) {
		return img.ID, nil
	}
	f, err := os.Open(b.path)
	if err != nil {
		return "", fmt.Errorf("open the own binary for the relay: %w", err)
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return "", err
	}
	log.Info("importing the relay image", "image", b.tag)
	pr, pw := io.Pipe()
	go func() { pw.CloseWithError(writeRelayTar(pw, f, fi.Size())) }()
	err = d.ImageImport(ctx, pr, b.tag, []string{`ENTRYPOINT ["/` + relayBin + `"]`})
	_ = pr.Close()
	if err != nil {
		return "", fmt.Errorf("import the relay image: %w", err)
	}
	img, err := d.ImageInspect(ctx, b.tag)
	if err != nil {
		return "", err
	}
	if !digestPattern.MatchString(img.ID) {
		return "", fmt.Errorf("relay image %s: unexpected image ID %q", b.tag, img.ID)
	}
	return img.ID, nil
}

// writeRelayTar writes a tar archive with the one file /vos-supervisor,
// owned by root, mode 0755, with a fixed time.
func writeRelayTar(w io.Writer, r io.Reader, size int64) error {
	tw := tar.NewWriter(w)
	if err := tw.WriteHeader(&tar.Header{
		Typeflag: tar.TypeReg, Name: relayBin, Mode: 0o755, Size: size, ModTime: time.Unix(0, 0), Format: tar.FormatUSTAR,
	}); err != nil {
		return err
	}
	if _, err := io.CopyN(tw, r, size); err != nil {
		return err
	}
	return tw.Close()
}
