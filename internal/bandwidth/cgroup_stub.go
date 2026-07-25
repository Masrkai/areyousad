// Stub: replaced by real bpf2go output when `make generate` is run on a Nix machine.
// Run: go generate ./internal/bandwidth/
package bandwidth

import (
	"fmt"
	"io"

	"github.com/cilium/ebpf"
	"github.com/cilium/ebpf/rlimit"
)

type bandwidthCgroupObjects struct {
	bandwidthCgroupPrograms
	bandwidthCgroupMaps
}

type bandwidthCgroupPrograms struct {
	CgroupIngress    *ebpf.Program `ebpf:"cgroup_ingress"`
	CgroupEgress     *ebpf.Program `ebpf:"cgroup_egress"`
	EmitCgroupSample *ebpf.Program `ebpf:"emit_cgroup_sample"`
}

type bandwidthCgroupMaps struct {
	CgroupStats   *ebpf.Map `ebpf:"cgroup_stats"`
	CgroupSamples *ebpf.Map `ebpf:"cgroup_samples"`
}

func loadBandwidthCgroupObjects(obj interface{}, opts *ebpf.CollectionOptions) error {
	if err := rlimit.RemoveMemlock(); err != nil {
		return fmt.Errorf("remove memlock: %w", err)
	}
	return fmt.Errorf("bandwidth_cgroup bpf2go output not generated; run 'make generate' on a Nix machine with clang + libbpf + linux headers")
}

func (o *bandwidthCgroupObjects) Close() error {
	var errs []error
	if o.CgroupIngress != nil {
		errs = append(errs, o.CgroupIngress.Close())
	}
	if o.CgroupEgress != nil {
		errs = append(errs, o.CgroupEgress.Close())
	}
	if o.EmitCgroupSample != nil {
		errs = append(errs, o.EmitCgroupSample.Close())
	}
	if o.CgroupStats != nil {
		errs = append(errs, o.CgroupStats.Close())
	}
	if o.CgroupSamples != nil {
		errs = append(errs, o.CgroupSamples.Close())
	}
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

var _ io.Closer = (*bandwidthCgroupObjects)(nil)
