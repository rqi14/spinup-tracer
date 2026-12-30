package attrib

import "testing"

func TestContainerName(t *testing.T) {
	for _, c := range []struct {
		name, image, label, want string
	}{
		{"silly_gauss", "vendor/media:10.9", "", "image:vendor/media"},
		{"bold_cerf2", "registry.example:5000/a/b", "", "image:registry.example:5000/a/b"},
		{"silly_gauss", "vendor/media@sha256:0011", "", "image:vendor/media"},
		{"silly_gauss", "sha256:0011", "", "silly_gauss"},
		{"silly_gauss", "0011aabbccdd", "", "silly_gauss"},
		{"silly_gauss", "vendor/media", "net.unraid.docker.managed", "silly_gauss"},
		{"busy_worker", "vendor/media", "", "busy_worker"},
		{"brave_browser", "vendor/media", "", "brave_browser"},
		{"nginx_proxy", "nginx", "", "nginx_proxy"},
		{"media-server", "vendor/media", "", "media-server"},
	} {
		if got := containerName(c.name, c.image, map[string]string{c.label: "x"}); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}
