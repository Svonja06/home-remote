# Example home inventory (template)

Use this as a checklist when you set up Home Remote on your own machines. It is **not** a survey of any real network. Replace every placeholder with your values, and keep the filled-in copy off git.

## What to record (privately)

- LAN prefix, gateway, and whether you will use DHCP reservations
- How you reach machines off-LAN (Tailscale, or another VPN). Prefer a tailnet over router port forwards.
- For each PC: hostname, OS, LAN IP, Tailscale IP or MagicDNS name, MAC address, and whether Wake-on-LAN works from **sleep** and from **full shutdown**
- Where the agent will listen (default `0.0.0.0:9843`) and which CIDRs should be allowed
- Optional: self-hosted RustDesk (`hbbs`/`hbbr`) or MeshCentral, and the server's LAN / tailnet address — not a public IP unless you have a reason

## Typical example values (placeholders only)

| Role | Example name | Example LAN IP | Example MAC |
| --- | --- | --- | --- |
| Desktop you want to wake | Desktop PC | `192.168.1.50` | `AA:BB:CC:DD:EE:FF` |
| Always-on laptop or mini PC | Laptop | `192.168.1.51` | `AA:BB:CC:DD:EE:00` |
| Broadcast | — | `192.168.1.255` | — |
| Example Tailscale CGNAT | — | `100.64.0.2` (desktop), `100.64.0.3` (laptop) | — |
| Agent URL | — | `http://192.168.1.50:9843` or `http://host:9843` | — |

The example LAN (`192.168.1.0/24`) and Tailscale range (`100.64.0.0/10`) in `agent/config.example.json` are generic defaults. Change them to match your network.

## Wake-on-LAN checklist

- Windows: Fast Startup off; NIC "Wake on Magic Packet" (and shutdown wake if you want S5) enabled; energy-efficient Ethernet off if it blocks WoL; firewall profile Private or an explicit allow rule
- BIOS/UEFI: ErP / deep sleep off; Power On By PCI-E or Wake on LAN on (wording varies)
- Confirm a magic packet from the phone (or `wake-desktop`) actually brings the machine back, both from sleep and from a full shutdown if you need that
