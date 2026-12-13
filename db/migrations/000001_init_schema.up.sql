-- Metadata Server v0.1 / MySQL 8.4 / IPv4 only
-- Apply to an existing, empty database as a migration administrator.
-- Configure UTC on every application DB connection as well.
SET SESSION time_zone = '+00:00';

CREATE TABLE hypervisors (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    name VARCHAR(63) NOT NULL,
    management_ip INT UNSIGNED NOT NULL,
    description VARCHAR(255) NULL,
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
    PRIMARY KEY (id),
    UNIQUE KEY uq_hypervisors_name (name),
    UNIQUE KEY uq_hypervisors_management_ip (management_ip)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE networks (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    name VARCHAR(63) NOT NULL,
    network_address INT UNSIGNED NOT NULL,
    prefix_length TINYINT UNSIGNED NOT NULL,
    gateway INT UNSIGNED NOT NULL,
    nameservers JSON NOT NULL,
    dhcp_start INT UNSIGNED NULL,
    dhcp_end INT UNSIGNED NULL,
    description VARCHAR(255) NULL,
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
    PRIMARY KEY (id),
    UNIQUE KEY uq_networks_name (name),
    UNIQUE KEY uq_networks_cidr (network_address, prefix_length),
    CONSTRAINT ck_networks_prefix CHECK (prefix_length BETWEEN 1 AND 30),
    CONSTRAINT ck_networks_nameservers CHECK (JSON_TYPE(nameservers) = 'ARRAY'),
    CONSTRAINT ck_networks_dhcp_range CHECK (
        (dhcp_start IS NULL AND dhcp_end IS NULL)
        OR (dhcp_start IS NOT NULL AND dhcp_end IS NOT NULL AND dhcp_start <= dhcp_end)
    )
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE ssh_keys (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    name VARCHAR(100) NOT NULL,
    key_type VARCHAR(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    public_key TEXT NOT NULL,
    fingerprint BINARY(32) NOT NULL,
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
    PRIMARY KEY (id),
    UNIQUE KEY uq_ssh_keys_fingerprint (fingerprint)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE instances (
    id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    hypervisor_id BIGINT UNSIGNED NOT NULL,
    hostname VARCHAR(63) NOT NULL,
    role VARCHAR(63) NOT NULL,
    environment VARCHAR(32) NOT NULL,
    description VARCHAR(255) NULL,
    metadata_token_hash BINARY(32) NOT NULL,
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
    PRIMARY KEY (id),
    UNIQUE KEY uq_instances_hostname (hostname),
    UNIQUE KEY uq_instances_metadata_token_hash (metadata_token_hash),
    KEY idx_instances_hypervisor (hypervisor_id),
    CONSTRAINT fk_instances_hypervisor FOREIGN KEY (hypervisor_id)
        REFERENCES hypervisors (id) ON DELETE RESTRICT ON UPDATE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE network_interfaces (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    instance_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    network_id BIGINT UNSIGNED NOT NULL,
    name VARCHAR(32) NOT NULL,
    mac_address BINARY(6) NOT NULL,
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
    PRIMARY KEY (id),
    UNIQUE KEY uq_interfaces_instance_name (instance_id, name),
    UNIQUE KEY uq_interfaces_mac (mac_address),
    UNIQUE KEY uq_interfaces_id_network (id, network_id),
    KEY idx_interfaces_network (network_id),
    CONSTRAINT fk_interfaces_instance FOREIGN KEY (instance_id)
        REFERENCES instances (id) ON DELETE CASCADE ON UPDATE RESTRICT,
    CONSTRAINT fk_interfaces_network FOREIGN KEY (network_id)
        REFERENCES networks (id) ON DELETE RESTRICT ON UPDATE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE ip_addresses (
    id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
    network_id BIGINT UNSIGNED NOT NULL,
    interface_id BIGINT UNSIGNED NULL,
    ip_address INT UNSIGNED NOT NULL,
    -- NULL interface_id = reserved; non-NULL = assigned. Derive in SELECT/API.
    description VARCHAR(255) NULL,
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
    PRIMARY KEY (id),
    UNIQUE KEY uq_ip_addresses_network_ip (network_id, ip_address),
    KEY idx_ip_addresses_interface_network (interface_id, network_id),
    CONSTRAINT fk_ip_addresses_network FOREIGN KEY (network_id)
        REFERENCES networks (id) ON DELETE RESTRICT ON UPDATE RESTRICT,
    CONSTRAINT fk_ip_addresses_interface_network FOREIGN KEY (interface_id, network_id)
        REFERENCES network_interfaces (id, network_id) ON DELETE CASCADE ON UPDATE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE instance_ssh_keys (
    instance_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    ssh_key_id BIGINT UNSIGNED NOT NULL,
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    PRIMARY KEY (instance_id, ssh_key_id),
    KEY idx_instance_ssh_keys_key (ssh_key_id),
    CONSTRAINT fk_instance_ssh_keys_instance FOREIGN KEY (instance_id)
        REFERENCES instances (id) ON DELETE CASCADE ON UPDATE RESTRICT,
    CONSTRAINT fk_instance_ssh_keys_key FOREIGN KEY (ssh_key_id)
        REFERENCES ssh_keys (id) ON DELETE RESTRICT ON UPDATE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE cloud_configs (
    instance_id CHAR(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
    username VARCHAR(32) NOT NULL,
    timezone VARCHAR(64) NOT NULL DEFAULT 'Asia/Tokyo',
    ssh_pwauth BOOLEAN NOT NULL DEFAULT FALSE,
    disable_root BOOLEAN NOT NULL DEFAULT TRUE,
    sudo_nopasswd BOOLEAN NOT NULL DEFAULT FALSE,
    package_update BOOLEAN NOT NULL DEFAULT FALSE,
    packages JSON NULL,
    vendor_data TEXT NULL,
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6) ON UPDATE CURRENT_TIMESTAMP(6),
    PRIMARY KEY (instance_id),
    CONSTRAINT fk_cloud_configs_instance FOREIGN KEY (instance_id)
        REFERENCES instances (id) ON DELETE CASCADE ON UPDATE RESTRICT,
    CONSTRAINT ck_cloud_configs_flags CHECK (
        ssh_pwauth IN (0, 1) AND disable_root IN (0, 1)
        AND sudo_nopasswd IN (0, 1) AND package_update IN (0, 1)
    ),
    CONSTRAINT ck_cloud_configs_packages CHECK (packages IS NULL OR JSON_TYPE(packages) = 'ARRAY')
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;
