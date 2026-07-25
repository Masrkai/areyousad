//go:build ignore

#include "headers/common.h"

char __license[] SEC("license") = "Dual MIT/GPL";

#define AF_INET 2
#define MAX_CGROUPS 1024

struct cgroup_counter {
	__u64 rx_bytes;
	__u64 rx_packets;
	__u64 tx_bytes;
	__u64 tx_packets;
};

struct {
	__uint(type, BPF_MAP_TYPE_PERCPU_HASH);
	__type(key, __u64);     // cgroup id
	__type(value, struct cgroup_counter);
	__uint(max_entries, MAX_CGROUPS);
} cgroup_stats SEC(".maps");

struct {
	__uint(type, BPF_MAP_TYPE_RINGBUF);
	__uint(max_entries, 1 << 24);
} cgroup_samples SEC(".maps");

struct cgroup_sample_event {
	__u64 cgroup_id;
	__u64 rx_bytes;
	__u64 rx_packets;
	__u64 tx_bytes;
	__u64 tx_packets;
	__u64 timestamp;
};

SEC("cgroup/inet_ingress")
int cgroup_ingress(struct __sk_buff *skb) {
	__u64 cgroup_id = bpf_get_current_cgroup_id();
	if (cgroup_id == 0) return 1;

	struct cgroup_counter zero = {};
	struct cgroup_counter *cnt = bpf_map_lookup_elem(&cgroup_stats, &cgroup_id);
	if (!cnt) {
		bpf_map_update_elem(&cgroup_stats, &cgroup_id, &zero, BPF_NOEXIST);
		cnt = bpf_map_lookup_elem(&cgroup_stats, &cgroup_id);
		if (!cnt) return 1;
	}

	__u32 len = skb->len;
	cnt->rx_bytes += len;
	cnt->rx_packets += 1;
	return 1;
}

SEC("cgroup/skb")
int cgroup_egress(struct __sk_buff *skb) {
	__u64 cgroup_id = bpf_get_current_cgroup_id();
	if (cgroup_id == 0) return 1;

	struct cgroup_counter zero = {};
	struct cgroup_counter *cnt = bpf_map_lookup_elem(&cgroup_stats, &cgroup_id);
	if (!cnt) {
		bpf_map_update_elem(&cgroup_stats, &cgroup_id, &zero, BPF_NOEXIST);
		cnt = bpf_map_lookup_elem(&cgroup_stats, &cgroup_id);
		if (!cnt) return 1;
	}

	__u32 len = skb->len;
	cnt->tx_bytes += len;
	cnt->tx_packets += 1;
	return 1;
}

SEC("kprobe/tick_sched_timer")
int emit_cgroup_sample(struct pt_regs *ctx) {
	__u64 now = bpf_ktime_get_ns();

	struct cgroup_sample_event *evt = bpf_ringbuf_reserve(&cgroup_samples, sizeof(*evt), 0);
	if (!evt) return 0;

	evt->cgroup_id = 0xFFFFFFFFFFFFFFFF; // flush marker
	evt->timestamp = now;
	bpf_ringbuf_submit(evt, 0);
	return 0;
}
