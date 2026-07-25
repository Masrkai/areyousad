//go:generate go run github.com/cilium/ebpf/cmd/bpf2go -cc clang -cflags "-I/nix/store/mjgmwddklgk1j6m7g4djsfmphwfs56wp-linux-headers-static-6.18.7/include -I/nix/store/b2f0cn980wsjfh2l1hczga2mlai0djnp-libbpf-1.7.0/include" -no-strip bandwidth ../../bpf/bandwidth.c
//go:generate go run github.com/cilium/ebpf/cmd/bpf2go -cc clang -cflags "-I/nix/store/mjgmwddklgk1j6m7g4djsfmphwfs56wp-linux-headers-static-6.18.7/include -I/nix/store/b2f0cn980wsjfh2l1hczga2mlai0djnp-libbpf-1.7.0/include" -no-strip process ../../bpf/process.c
//go:generate go run github.com/cilium/ebpf/cmd/bpf2go -cc clang -cflags "-I/nix/store/mjgmwddklgk1j6m7g4djsfmphwfs56wp-linux-headers-static-6.18.7/include -I/nix/store/b2f0cn980wsjfh2l1hczga2mlai0djnp-libbpf-1.7.0/include" -no-strip bandwidth_cgroup ../../bpf/bandwidth_cgroup.c

package bandwidth

import (
	_ "embed"
)

//go:embed bandwidth_bpfeb.o
var BandwidthBPFEB []byte

//go:embed bandwidth_bpfel.o
var BandwidthBPFEL []byte

//go:embed process_bpfeb.o
var ProcessBPFEB []byte

//go:embed process_bpfel.o
var ProcessBPFEL []byte

//go:embed bandwidth_cgroup_bpfeb.o
var BandwidthCgroupBPFEB []byte

//go:embed bandwidth_cgroup_bpfel.o
var BandwidthCgroupBPFEL []byte
