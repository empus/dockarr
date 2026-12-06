package host

import (
	"os"
	"os/exec"
	"path/filepath"
)

// UseDockerDesktop points dockarr at Docker Desktop's per-user socket and CLI
// when the standard ones are missing, as on macOS with a user-level install
// (~/.docker/run/docker.sock and ~/.docker/bin). It changes nothing otherwise.
func UseDockerDesktop() {
	home, err := os.UserHomeDir()
	if err != nil {
		return
	}
	if os.Getenv("DOCKER_HOST") == "" && !exists("/var/run/docker.sock") {
		if sock := filepath.Join(home, ".docker", "run", "docker.sock"); exists(sock) {
			os.Setenv("DOCKER_HOST", "unix://"+sock)
		}
	}
	if _, err := exec.LookPath("docker"); err != nil {
		for _, dir := range []string{filepath.Join(home, ".docker", "bin"), "/Applications/Docker.app/Contents/Resources/bin"} {
			if exists(filepath.Join(dir, "docker")) {
				os.Setenv("PATH", os.Getenv("PATH")+string(os.PathListSeparator)+dir)
				return
			}
		}
	}
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
