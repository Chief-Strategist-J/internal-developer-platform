/*
ALGORITHM & ARCHITECTURE BLUEPRINT: LOCAL IMAGE ADAPTER (V.3 role 11)

 1. Role:
    - Reads the id of a built image and streams `docker save` from the platform's docker daemon.
 2. Invariants:
    - Argument list only; the tag passed the image build pattern before it reaches the docker CLI.
*/
package adapters

import (
	"context"
	"io"
	"os/exec"

	"internal-developer-platform/src/infra/clients/imagebuild"
)

const dockerCLI = "docker"

type DockerImages struct{}

func (DockerImages) Digest(ctx context.Context, tag string) (string, error) {
	return imagebuild.ImageID(ctx, tag)
}

type savedImage struct {
	io.ReadCloser
	cmd *exec.Cmd
}

// Close also reaps docker save; closing the pipe first stops it when the reader gave up.
func (s savedImage) Close() error {
	_ = s.ReadCloser.Close()
	return s.cmd.Wait()
}

func (d DockerImages) Save(ctx context.Context, tag string) (io.ReadCloser, error) {
	if _, err := d.Digest(ctx, tag); err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, dockerCLI, "save", tag)
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		return nil, err
	}
	return savedImage{ReadCloser: out, cmd: cmd}, nil
}
