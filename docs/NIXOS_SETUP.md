# NixOS Setup Guide for areyousad

This guide covers building and running `areyousad` with cgroup-v2 bandwidth monitoring on NixOS.

## Nix Shell (Development)

Use this `shell.nix` to get all build dependencies:

```nix
{ pkgs ? import <nixpkgs> {} }:
pkgs.mkShell {
  buildInputs = with pkgs; [
    go
    clang
    llvm
    linuxHeaders
    libbpf
    pkg-config
  ];

  shellHook = ''
    echo "areyousad development shell"
    echo "Run 'make generate' to compile eBPF programs"
    echo "Run 'make build' to build the binary"
  '';
}
```

Run `nix-shell` to enter, then:

```bash
make generate   # produces bpf2go bindings + .o files
make build      # builds ./areyousad
sudo ./areyousad -config config.toml -db /var/lib/areyousad/monitor.db
```

## NixOS Module (Deployment)

Place this in `/etc/nixos/modules/areyousad.nix`:

```nix
{ config, lib, pkgs, ... }:
let
  areyousad = pkgs.buildGoModule {
    name = "areyousad";
    src = ./path-to-source;
    vendorHash = "sha256-...";  # replace with actual hash
    nativeBuildInputs = with pkgs; [ clang linuxHeaders libbpf ];
    preBuild = "make generate";
    subPackages = [ "cmd/areyousad" ];
  };
in
{
  environment.systemPackages = [ areyousad areyousad-tui ];

  systemd.services.areyousad = {
    description = "Bandwidth Counter & Down Detector";
    after = [ "network.target" ];
    wantedBy = [ "multi-user.target" ];
    serviceConfig = {
      ExecStart = "${areyousad}/bin/areyousad -config /etc/areyousad/config.toml -db /var/lib/areyousad/monitor.db";
      Restart = "always";
      RestartSec = "5";
      AmbientCapabilities = "CAP_BPF CAP_PERFMON CAP_SYS_ADMIN CAP_DAC_READ_SEARCH";
      CapabilityBoundingSet = "CAP_BPF CAP_PERFMON CAP_SYS_ADMIN CAP_DAC_READ_SEARCH";
      NoNewPrivileges = false;
      ProtectSystem = "full";
      ProtectHome = true;
      PrivateTmp = true;
      StateDirectory = "areyousad";
    };
  };

  # Enable cgroup v2 BPF support in kernel
  boot.kernelModules = [ "bpf" ];
  boot.kernel.sysctl = {
    "kernel.bpf_stats_enabled" = 1;
  };
}
```

## Required Kernel Config

Kernel 5.7+ with these options enabled:

```
CONFIG_CGROUPS=y
CONFIG_CGROUP_BPF=y
CONFIG_CGROUP_NET_CLASSID=y
CONFIG_BPF=y
CONFIG_BPF_SYSCALL=y
CONFIG_BPF_STREAM_PARSER=y
```

NixOS enables these by default on 5.7+ kernels. Verify with:

```bash
zgrep CONFIG_CGROUP_BPF /proc/config.gz
```

## Verification

```bash
# Check cgroup v2 is mounted
mount | grep cgroup2

# List systemd service cgroups
ls /sys/fs/cgroup/system.slice/*.service

# Run areyousad
sudo areyousad -config /etc/areyousad/config.toml

# Run TUI (read-only mode)
areyousad-tui -db /var/lib/areyousad/monitor.db
```
