//go:build ignore

#include "headers/common.h"

char __license[] SEC("license") = "Dual MIT/GPL";

#define AF_INET 2
#define TASK_COMM_LEN 16

// CO-RE compatible struct definitions
struct sock_common {
	union {
		struct {
			__be32 skc_daddr;
			__be32 skc_rcv_saddr;
		};
	};
	union {
		__u32 _;
	};
	union {
		struct {
			__be16 skc_dport;
			__u16  skc_num;
		};
	};
	unsigned short skc_family;
} __attribute__((preserve_access_index));

struct sock {
	struct sock_common __sk_common;
} __attribute__((preserve_access_index));

// Ring buffer for process events
struct {
	__uint(type, BPF_MAP_TYPE_RINGBUF);
	__uint(max_entries, 1 << 24);
} events SEC(".maps");

struct process_event {
	__u32 pid;
	__u32 tid;
	char  comm[TASK_COMM_LEN];
	__u16 sport;
	__be16 dport;
	__be32 saddr;
	__be32 daddr;
	__u8  protocol; // 6 = TCP, 17 = UDP
	__u8  type;     // 0 = connect, 1 = close
};

// fentry on tcp_connect
SEC("fentry/tcp_connect")
int BPF_PROG(tcp_connect, struct sock *sk) {
	if (sk->__sk_common.skc_family != AF_INET) {
		return 0;
	}

	struct process_event *evt = bpf_ringbuf_reserve(&events, sizeof(*evt), 0);
	if (!evt) {
		return 0;
	}

	evt->pid = bpf_get_current_pid_tgid() >> 32;
	evt->tid = bpf_get_current_pid_tgid() & 0xFFFFFFFF;
	bpf_get_current_comm(&evt->comm, TASK_COMM_LEN);
	
	evt->saddr = sk->__sk_common.skc_rcv_saddr;
	evt->daddr = sk->__sk_common.skc_daddr;
	evt->dport = sk->__sk_common.skc_dport;
	evt->sport = bpf_ntohs(sk->__sk_common.skc_num);
	evt->protocol = 6; // TCP
	evt->type = 0;     // connect

	bpf_ringbuf_submit(evt, 0);
	return 0;
}

// fentry on tcp_close
SEC("fentry/tcp_close")
int BPF_PROG(tcp_close, struct sock *sk) {
	if (sk->__sk_common.skc_family != AF_INET) {
		return 0;
	}

	struct process_event *evt = bpf_ringbuf_reserve(&events, sizeof(*evt), 0);
	if (!evt) {
		return 0;
	}

	evt->pid = bpf_get_current_pid_tgid() >> 32;
	evt->tid = bpf_get_current_pid_tgid() & 0xFFFFFFFF;
	bpf_get_current_comm(&evt->comm, TASK_COMM_LEN);
	
	evt->saddr = sk->__sk_common.skc_rcv_saddr;
	evt->daddr = sk->__sk_common.skc_daddr;
	evt->dport = sk->__sk_common.skc_dport;
	evt->sport = bpf_ntohs(sk->__sk_common.skc_num);
	evt->protocol = 6; // TCP
	evt->type = 1;     // close

	bpf_ringbuf_submit(evt, 0);
	return 0;
}