# proxmox-lxc Specification

## Purpose
TBD - created by archiving change add-proxmox-lxc. Update Purpose after archive.

## Requirements

### Requirement: One command on the Proxmox host creates a working Veritmo container

`scripts/proxmox/veritmo-lxc.sh` run on a Proxmox host SHALL create an Ubuntu 24.04 LXC, install Veritmo unattended inside, install the service, and print the address, the token and the setup page address; with `--gpu nvidia` it SHALL pass the card and install inside the NVIDIA userland of exactly the host driver's version, failing with a clear message when they cannot match.

#### Scenario: Container with the card
- **WHEN** the script runs with `--gpu nvidia` on a host whose driver is 580.x
- **THEN** the container's `nvidia-smi` shows the card with driver 580.x and Veritmo's tier is computed for it

#### Scenario: Container without a card
- **WHEN** the script runs with `--gpu none`
- **THEN** Veritmo is installed for the CPU and the printed tier is Mierder 🥔 / Potato

### Requirement: The container is light and its heavy folders are the host's

The script SHALL create the container with a small disk (16 GB by default) and, when given `--share-models` or `--share-media`, SHALL bind-mount that folder of the host into the container, install with the models in it and keep what is generated in it, and SHALL check from inside that the folder can be written, saying how to fix the ownership of the host folder when it cannot.

#### Scenario: Shared folders
- **WHEN** the script runs with `--share-models /tank/models --share-media /tank/media`
- **THEN** the container has both mounts, `models/` of the install leads to the first, the service keeps what is generated in the second, and they survive removing the container

#### Scenario: A folder the container cannot write
- **WHEN** the host folder belongs to a user that the unprivileged container cannot write as
- **THEN** the script says so, with the `chown` that fixes it, instead of failing in the middle of the install

### Requirement: A container's memory limit is the machine's RAM for Veritmo

When the server runs under a cgroup memory limit, the machine detection SHALL report that limit as the RAM, and the memory cap SHALL not add a second limit.

#### Scenario: LXC with 32 GB on a 64 GB host
- **WHEN** Veritmo runs in an LXC limited to 32 GB on a 64 GB host
- **THEN** `veritmo machine` reports 32 GB of RAM
