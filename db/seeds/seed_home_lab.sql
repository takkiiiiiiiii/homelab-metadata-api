-- Optional one-time environment seed. Review IP addresses before executing.
-- Future nodes, DHCP leases, SSH keys and planned MetalLB ranges are not seeded.
SET SESSION time_zone = '+00:00';
START TRANSACTION;

INSERT INTO hypervisors (name, management_ip, description)
VALUES ('vm-host', INET_ATON('192.168.100.20'), 'KVM/libvirt physical host');

INSERT INTO networks (name, network_address, prefix_length, gateway, nameservers, dhcp_start, dhcp_end, description)
VALUES ('home-lan', INET_ATON('192.168.100.0'), 24,
        INET_ATON('192.168.100.1'), JSON_ARRAY('8.8.8.8', '1.1.1.1'),
        INET_ATON('192.168.100.150'), INET_ATON('192.168.100.191'), 'Home LAN');

SET @home_network_id = LAST_INSERT_ID();

INSERT INTO ip_addresses (network_id, interface_id, ip_address, description)
VALUES
    (@home_network_id, NULL, INET_ATON('192.168.100.1'), 'RTX810 gateway'),
    (@home_network_id, NULL, INET_ATON('192.168.100.10'), 'www3'),
    (@home_network_id, NULL, INET_ATON('192.168.100.15'), 'metadata01'),
    (@home_network_id, NULL, INET_ATON('192.168.100.20'), 'vm-host');

COMMIT;
