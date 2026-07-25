//go:build ignore

#include "headers/common.h"

char __license[] SEC("license") = "Dual MIT/GPL";

#define MAX_INTERFACES 64

// Per-interface, per-CPU counters for RX bytes and packets
struct {
	__uint(type, BPF_MAP_TYPE_PERCPU_ARRAY);
	__type(key, __u32);
	__type(value, struct counter);
	__uint(max_entries, MAX_INTERFACES);
} rx_bytes SEC(".maps");

struct {
	__uint(type, BPF_MAP_TYPE_PERCPU_ARRAY);
	__type(key, __u32);
	__type(value, struct counter);
	__uint(max_entries, MAX_INTERFACES);
} rx_packets SEC(".maps");

// Ring buffer for periodic samples
struct {
	__uint(type, BPF_MAP_TYPE_RINGBUF);
	__uint(max_entries, 1 << 24);
} samples SEC(".maps");

struct counter {
	__u64 bytes;
	__u64 packets;
};

struct sample_event {
	__u32 ifindex;
	__u64 bytes;
	__u64 packets;
	__u64 timestamp;
};

static __always_inline void add_counter(struct counter *cnt, __u32 len) {
	if (cnt) {
		cnt->bytes += len;
		cnt->packets += 1;
	}
}

SEC("xdp")
int xdp_prog_func(struct xdp_md *ctx) {
	__u32 ifindex = ctx->ingress_ifindex;
	if (ifindex == 0 || ifindex >= MAX_INTERFACES) {
		return XDP_PASS;
	}

	void *data_end = (void *)(long)ctx->data_end;
	void *data = (void *)(long)ctx->data;
	__u32 len = data_end - data;

	// Update RX bytes
	__u32 key = ifindex;
	struct counter *rx_b = bpf_map_lookup_elem(&rx_bytes, &key);
	add_counter(rx_b, len);

	// Update RX packets
	struct counter *rx_p = bpf_map_lookup_elem(&rx_packets, &key);
	add_counter(rx_p, len);

	return XDP_PASS;
}

// Periodic sample emission (called from userspace via timer)
SEC("kprobe/tick_sched_timer")
int emit_sample(struct pt_regs *ctx) {
	__u64 now = bpf_ktime_get_ns();

	// We can't iterate maps from BPF, so we emit a flush marker
	// Userspace reads all per-CPU counters and computes deltas
	struct sample_event *evt = bpf_ringbuf_reserve(&samples, sizeof(*evt), 0);
	if (!evt) {
		return 0;
	}

	evt->ifindex = 0xFFFFFFFF; // Flush marker
	evt->timestamp = now;
	bpf_ringbuf_submit(evt, 0);

	return 0;
}