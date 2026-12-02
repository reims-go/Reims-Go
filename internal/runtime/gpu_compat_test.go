package runtime

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Nwflower/reims-go/internal/config"
	"github.com/Nwflower/reims-go/internal/host"
)

func TestHostGPUCompatibilityFollowsActiveRuntime(t *testing.T) {
	cfg := &config.Config{DataRoot: t.TempDir()}
	for commit, manifest := range map[string]string{
		"2df30ff":   `{"commit":"2df30ff","capabilities":["display-fixed-mode"]}`,
		"candidate": `{"commit":"candidate","capabilities":["vulkan-shader-int64-fallback"]}`,
	} {
		dir := filepath.Join(cfg.RuntimesDir(), commit)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(manifest), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	iceLake := host.GPUInfo{
		Name:          "Intel(R) UHD Graphics",
		Kind:          host.GPUIntegrated,
		VendorID:      "8086",
		DeviceID:      "8a56",
		DriverVersion: "31.0.101.2145",
		VulkanVersion: "1.3.215",
		Compat:        host.GPUCompatUnsupported,
		CompatCode:    host.GPUCompatCodeMissingShaderInt64,
	}
	blocked := host.GPUInfo{
		Name: "Missing Vulkan extensions", Kind: host.GPUDiscrete, VulkanVersion: "1.3.215",
		Compat: host.GPUCompatUnsupported, CompatCode: "vulkan_missing_extensions",
	}
	report := host.Report{GPUs: []host.GPUInfo{iceLake, blocked}}
	for _, commit := range []string{"2df30ff", "candidate", "2df30ff"} {
		cfg.ActiveRuntime = commit
		active, err := ResolveActive(cfg)
		if err != nil || active.Commit != commit {
			t.Fatalf("resolve %s = %+v, %v", commit, active, err)
		}
		got := HostReportForRuntime(report, active)
		if commit == "candidate" {
			if got.RecommendedGPU == nil || got.RecommendedGPU.DeviceID != "8a56" ||
				got.RecommendedGPU.Compat != host.GPUCompatWarn || got.RecommendedGPU.CompatCode != host.GPUCompatCodeShaderInt64Fallback {
				t.Fatalf("candidate runtime should offer Ice Lake: %+v", got)
			}
			native := host.GPUInfo{
				Name: "Native-shaderInt64 GPU with a driver warning", Kind: host.GPUIntegrated,
				VulkanVersion: "1.3.215", Compat: host.GPUCompatWarn, CompatCode: "amd_legacy_win_driver",
			}
			withNative := host.Report{GPUs: []host.GPUInfo{iceLake, native}}
			recommended := HostReportForRuntime(withNative, active).RecommendedGPU
			if recommended == nil || recommended.Name != native.Name {
				t.Fatalf("native GPU should remain preferred: %+v", recommended)
			}
		} else if got.RecommendedGPU != nil || got.GPUs[0] != iceLake {
			t.Fatalf("old runtime should reject Ice Lake: %+v", got)
		}
		if got.GPUs[1] != blocked || report.GPUs[0] != iceLake {
			t.Fatalf("GPU selection changed the unsupported adapter or cached probes: %+v", got.GPUs)
		}
	}
}
