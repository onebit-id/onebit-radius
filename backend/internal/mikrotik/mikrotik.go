package mikrotik

import (
	"fmt"
	"radius/backend/internal/routeros"
)

type Client struct {
	Host     string
	Port     int
	Username string
	Password string
}

func NewClient(host string, port int, username, password string) *Client {
	if port == 0 {
		port = 8728
	}
	return &Client{
		Host:     host,
		Port:     port,
		Username: username,
		Password: password,
	}
}

func (c *Client) connect() (*routeros.Client, error) {
	address := fmt.Sprintf("%s:%d", c.Host, c.Port)
	return routeros.Dial(address, c.Username, c.Password)
}

func (c *Client) AddProfile(name, localAddress, rateLimit string) error {
	conn, err := c.connect()
	if err != nil {
		return fmt.Errorf("failed to connect to mikrotik: %w", err)
	}
	defer conn.Close()

	args := []string{
		"/ppp/profile/add",
		"=name=" + name,
		"=local-address=" + localAddress,
	}
	if rateLimit != "" {
		args = append(args, "=rate-limit="+rateLimit)
	}

	_, err = conn.RunArgs(args)
	if err != nil {
		return fmt.Errorf("mikrotik profile add error: %w", err)
	}
	return nil
}

func (c *Client) UpdateProfile(oldName, newName, localAddress, rateLimit string) error {
	conn, err := c.connect()
	if err != nil {
		return fmt.Errorf("failed to connect to mikrotik: %w", err)
	}
	defer conn.Close()

	// First, find the profile ID
	reply, err := conn.RunArgs([]string{"/ppp/profile/print", "?name=" + oldName})
	if err != nil {
		return fmt.Errorf("mikrotik profile find error: %w", err)
	}
	if len(reply.Re) == 0 {
		// Profile not found on Mikrotik, try to add it instead
		return c.AddProfile(newName, localAddress, rateLimit)
	}

	id := reply.Re[0].Map[".id"]

	args := []string{
		"/ppp/profile/set",
		"=.id=" + id,
		"=name=" + newName,
		"=local-address=" + localAddress,
	}
	if rateLimit != "" {
		args = append(args, "=rate-limit="+rateLimit)
	} else {
		// Clear rate-limit if empty
		args = append(args, "=rate-limit=")
	}

	_, err = conn.RunArgs(args)
	if err != nil {
		return fmt.Errorf("mikrotik profile update error: %w", err)
	}
	return nil
}

func (c *Client) RemoveProfile(name string) error {
	conn, err := c.connect()
	if err != nil {
		return fmt.Errorf("failed to connect to mikrotik: %w", err)
	}
	defer conn.Close()

	reply, err := conn.RunArgs([]string{"/ppp/profile/print", "?name=" + name})
	if err != nil {
		return fmt.Errorf("mikrotik profile find error: %w", err)
	}
	if len(reply.Re) == 0 {
		return nil // Not found, nothing to remove
	}

	id := reply.Re[0].Map[".id"]

	_, err = conn.RunArgs([]string{"/ppp/profile/remove", "=.id=" + id})
	if err != nil {
		return fmt.Errorf("mikrotik profile remove error: %w", err)
	}
	return nil
}

func (c *Client) ConfigureRadius(radiusIP, secret string) error {
	conn, err := c.connect()
	if err != nil {
		return fmt.Errorf("failed to connect to mikrotik: %w", err)
	}
	defer conn.Close()

	// Check if a radius client for this IP already exists
	reply, err := conn.RunArgs([]string{"/radius/print", "?address=" + radiusIP})
	if err != nil {
		return fmt.Errorf("mikrotik radius print error: %w", err)
	}

	if len(reply.Re) == 0 {
		// Add new radius client
		_, err = conn.RunArgs([]string{
			"/radius/add",
			"=address=" + radiusIP,
			"=secret=" + secret,
			"=service=ppp",
			"=require-message-auth=no",
		})
		if err != nil {
			return fmt.Errorf("mikrotik radius add error: %w", err)
		}
	} else {
		// Update existing
		id := reply.Re[0].Map[".id"]
		_, err = conn.RunArgs([]string{
			"/radius/set",
			"=.id=" + id,
			"=secret=" + secret,
			"=service=ppp",
			"=require-message-auth=no",
		})
		if err != nil {
			return fmt.Errorf("mikrotik radius set error: %w", err)
		}
	}
	return nil
}

func (c *Client) EnablePPPAAA() error {
	conn, err := c.connect()
	if err != nil {
		return fmt.Errorf("failed to connect to mikrotik: %w", err)
	}
	defer conn.Close()

	_, err = conn.RunArgs([]string{
		"/ppp/aaa/set",
		"=use-radius=yes",
	})
	if err != nil {
		return fmt.Errorf("mikrotik ppp aaa set error: %w", err)
	}
	return nil
}

func (c *Client) ConfigurePPPoEServer(interfaceName string) error {
	conn, err := c.connect()
	if err != nil {
		return fmt.Errorf("failed to connect to mikrotik: %w", err)
	}
	defer conn.Close()

	// Find if pppoe server exists on this interface
	reply, err := conn.RunArgs([]string{"/interface/pppoe-server/server/print", "?interface=" + interfaceName})
	if err != nil {
		return fmt.Errorf("mikrotik pppoe-server print error: %w", err)
	}

	if len(reply.Re) == 0 {
		_, err = conn.RunArgs([]string{
			"/interface/pppoe-server/server/add",
			"=interface=" + interfaceName,
			"=service-name=goradius-pppoe",
			"=disabled=no",
			"=one-session-per-host=yes",
		})
		if err != nil {
			return fmt.Errorf("mikrotik pppoe-server add error: %w", err)
		}
	} else {
		id := reply.Re[0].Map[".id"]
		_, err = conn.RunArgs([]string{
			"/interface/pppoe-server/server/set",
			"=.id=" + id,
			"=service-name=goradius-pppoe",
			"=disabled=no",
			"=one-session-per-host=yes",
		})
		if err != nil {
			return fmt.Errorf("mikrotik pppoe-server set error: %w", err)
		}
	}
	return nil
}

func (c *Client) AddHotspotProfile(name, rateLimit string) error {
	conn, err := c.connect()
	if err != nil {
		return fmt.Errorf("failed to connect to mikrotik: %w", err)
	}
	defer conn.Close()

	args := []string{
		"/ip/hotspot/user/profile/add",
		"=name=" + name,
	}
	if rateLimit != "" {
		args = append(args, "=rate-limit="+rateLimit)
	}

	_, err = conn.RunArgs(args)
	if err != nil {
		return fmt.Errorf("mikrotik hotspot profile add error: %w", err)
	}
	return nil
}

func (c *Client) UpdateHotspotProfile(oldName, newName, rateLimit string) error {
	conn, err := c.connect()
	if err != nil {
		return fmt.Errorf("failed to connect to mikrotik: %w", err)
	}
	defer conn.Close()

	reply, err := conn.RunArgs([]string{"/ip/hotspot/user/profile/print", "?name=" + oldName})
	if err != nil {
		return fmt.Errorf("mikrotik hotspot profile find error: %w", err)
	}
	if len(reply.Re) == 0 {
		return c.AddHotspotProfile(newName, rateLimit)
	}

	id := reply.Re[0].Map[".id"]
	args := []string{
		"/ip/hotspot/user/profile/set",
		"=.id=" + id,
		"=name=" + newName,
	}
	if rateLimit != "" {
		args = append(args, "=rate-limit="+rateLimit)
	} else {
		args = append(args, "=rate-limit=")
	}

	_, err = conn.RunArgs(args)
	if err != nil {
		return fmt.Errorf("mikrotik hotspot profile update error: %w", err)
	}
	return nil
}

func (c *Client) RemoveHotspotProfile(name string) error {
	conn, err := c.connect()
	if err != nil {
		return fmt.Errorf("failed to connect to mikrotik: %w", err)
	}
	defer conn.Close()

	reply, err := conn.RunArgs([]string{"/ip/hotspot/user/profile/print", "?name=" + name})
	if err != nil {
		return fmt.Errorf("mikrotik hotspot profile find error: %w", err)
	}
	if len(reply.Re) == 0 {
		return nil
	}

	id := reply.Re[0].Map[".id"]
	_, err = conn.RunArgs([]string{"/ip/hotspot/user/profile/remove", "=.id=" + id})
	if err != nil {
		return fmt.Errorf("mikrotik hotspot profile remove error: %w", err)
	}
	return nil
}

func (c *Client) RemoveActiveSession(username string) error {
	conn, err := c.connect()
	if err != nil {
		return fmt.Errorf("failed to connect to mikrotik: %w", err)
	}
	defer conn.Close()

	reply, err := conn.RunArgs([]string{"/ppp/active/print", "?name=" + username})
	if err != nil {
		return fmt.Errorf("mikrotik ppp active find error: %w", err)
	}

	for _, re := range reply.Re {
		id := re.Map[".id"]
		if id != "" {
			_, _ = conn.RunArgs([]string{"/ppp/active/remove", "=.id=" + id})
		}
	}
	return nil
}

func (c *Client) ConfigureIsolirRules(portalServerIP string, isolirPoolSrcRange string) error {
	conn, err := c.connect()
	if err != nil {
		return fmt.Errorf("failed to connect to mikrotik: %w", err)
	}
	defer conn.Close()

	// 1. Ensure ISOLIR-ALLOW address list has the portal server IP
	reply, err := conn.RunArgs([]string{"/ip/firewall/address-list/print", "?list=ISOLIR-ALLOW", "?address=" + portalServerIP})
	if err == nil && len(reply.Re) == 0 {
		_, _ = conn.RunArgs([]string{
			"/ip/firewall/address-list/add",
			"=list=ISOLIR-ALLOW",
			"=address=" + portalServerIP,
			"=comment=OneBit-Radius Portal Server",
		})
	}

	// 2. Add/Update NAT redirect rule for HTTP traffic from ISOLIR list & isolir pool range
	natReply, err := conn.RunArgs([]string{"/ip/firewall/nat/print", "?comment=OneBit-Radius Isolir Redirect"})
	if err == nil {
		if len(natReply.Re) == 0 {
			args := []string{
				"/ip/firewall/nat/add",
				"=chain=dstnat",
				"=action=dst-nat",
				"=to-addresses=" + portalServerIP,
				"=to-ports=80",
				"=protocol=tcp",
				"=dst-port=80",
				"=dst-address-list=!ISOLIR-ALLOW",
				"=comment=OneBit-Radius Isolir Redirect",
			}
			if isolirPoolSrcRange != "" {
				args = append(args, "=src-address="+isolirPoolSrcRange)
			} else {
				args = append(args, "=src-address-list=ISOLIR")
			}
			_, _ = conn.RunArgs(args)
		} else {
			id := natReply.Re[0].Map[".id"]
			args := []string{
				"/ip/firewall/nat/set",
				"=.id=" + id,
				"=to-addresses=" + portalServerIP,
				"=to-ports=80",
				"=protocol=tcp",
				"=dst-port=80",
				"=dst-address-list=!ISOLIR-ALLOW",
			}
			if isolirPoolSrcRange != "" {
				args = append(args, "=src-address="+isolirPoolSrcRange, "=src-address-list=")
			} else {
				args = append(args, "=src-address-list=ISOLIR", "=src-address=")
			}
			_, _ = conn.RunArgs(args)
		}
	}

	// 3. Firewall Filter: Allow DNS UDP
	dnsUdpReply, err := conn.RunArgs([]string{"/ip/firewall/filter/print", "?comment=OneBit-Radius Isolir Allow DNS UDP"})
	if err == nil && len(dnsUdpReply.Re) == 0 {
		args := []string{
			"/ip/firewall/filter/add",
			"=chain=forward",
			"=action=accept",
			"=protocol=udp",
			"=dst-port=53",
			"=comment=OneBit-Radius Isolir Allow DNS UDP",
		}
		if isolirPoolSrcRange != "" {
			args = append(args, "=src-address="+isolirPoolSrcRange)
		} else {
			args = append(args, "=src-address-list=ISOLIR")
		}
		_, _ = conn.RunArgs(args)
	}

	// 4. Firewall Filter: Allow DNS TCP
	dnsTcpReply, err := conn.RunArgs([]string{"/ip/firewall/filter/print", "?comment=OneBit-Radius Isolir Allow DNS TCP"})
	if err == nil && len(dnsTcpReply.Re) == 0 {
		args := []string{
			"/ip/firewall/filter/add",
			"=chain=forward",
			"=action=accept",
			"=protocol=tcp",
			"=dst-port=53",
			"=comment=OneBit-Radius Isolir Allow DNS TCP",
		}
		if isolirPoolSrcRange != "" {
			args = append(args, "=src-address="+isolirPoolSrcRange)
		} else {
			args = append(args, "=src-address-list=ISOLIR")
		}
		_, _ = conn.RunArgs(args)
	}

	// 5. Firewall Filter: Allow Portal & Whitelist
	allowPortalReply, err := conn.RunArgs([]string{"/ip/firewall/filter/print", "?comment=OneBit-Radius Isolir Allow Portal"})
	if err == nil && len(allowPortalReply.Re) == 0 {
		args := []string{
			"/ip/firewall/filter/add",
			"=chain=forward",
			"=action=accept",
			"=dst-address-list=ISOLIR-ALLOW",
			"=comment=OneBit-Radius Isolir Allow Portal",
		}
		if isolirPoolSrcRange != "" {
			args = append(args, "=src-address="+isolirPoolSrcRange)
		} else {
			args = append(args, "=src-address-list=ISOLIR")
		}
		_, _ = conn.RunArgs(args)
	}

	// 6. Firewall Filter: Drop all other forward (including HTTPS 443)
	dropReply, err := conn.RunArgs([]string{"/ip/firewall/filter/print", "?comment=OneBit-Radius Isolir Drop Forward"})
	if err == nil && len(dropReply.Re) == 0 {
		args := []string{
			"/ip/firewall/filter/add",
			"=chain=forward",
			"=action=drop",
			"=comment=OneBit-Radius Isolir Drop Forward",
		}
		if isolirPoolSrcRange != "" {
			args = append(args, "=src-address="+isolirPoolSrcRange)
		} else {
			args = append(args, "=src-address-list=ISOLIR")
		}
		_, _ = conn.RunArgs(args)
	}

	return nil
}

func (c *Client) AddNatRule(poolName, srcAddress string) error {
	conn, err := c.connect()
	if err != nil {
		return fmt.Errorf("failed to connect to mikrotik: %w", err)
	}
	defer conn.Close()

	comment := fmt.Sprintf("OneBit-Radius NAT: %s", poolName)

	reply, err := conn.RunArgs([]string{"/ip/firewall/nat/print", "?comment=" + comment})
	if err != nil {
		return fmt.Errorf("mikrotik nat print error: %w", err)
	}

	if len(reply.Re) == 0 {
		_, err = conn.RunArgs([]string{
			"/ip/firewall/nat/add",
			"=chain=srcnat",
			"=action=masquerade",
			"=src-address=" + srcAddress,
			"=comment=" + comment,
		})
		if err != nil {
			return fmt.Errorf("mikrotik nat add error: %w", err)
		}
	} else {
		id := reply.Re[0].Map[".id"]
		_, err = conn.RunArgs([]string{
			"/ip/firewall/nat/set",
			"=.id=" + id,
			"=action=masquerade",
			"=src-address=" + srcAddress,
			"=comment=" + comment,
		})
		if err != nil {
			return fmt.Errorf("mikrotik nat update error: %w", err)
		}
	}
	return nil
}

func (c *Client) UpdateNatRule(oldPoolName, newPoolName, srcAddress string) error {
	conn, err := c.connect()
	if err != nil {
		return fmt.Errorf("failed to connect to mikrotik: %w", err)
	}
	defer conn.Close()

	oldComment := fmt.Sprintf("OneBit-Radius NAT: %s", oldPoolName)
	newComment := fmt.Sprintf("OneBit-Radius NAT: %s", newPoolName)

	reply, err := conn.RunArgs([]string{"/ip/firewall/nat/print", "?comment=" + oldComment})
	if err != nil {
		return fmt.Errorf("mikrotik nat find error: %w", err)
	}

	if len(reply.Re) == 0 {
		return c.AddNatRule(newPoolName, srcAddress)
	}

	id := reply.Re[0].Map[".id"]
	_, err = conn.RunArgs([]string{
		"/ip/firewall/nat/set",
		"=.id=" + id,
		"=src-address=" + srcAddress,
		"=comment=" + newComment,
	})
	if err != nil {
		return fmt.Errorf("mikrotik nat update error: %w", err)
	}
	return nil
}

func (c *Client) RemoveNatRule(poolName string) error {
	conn, err := c.connect()
	if err != nil {
		return fmt.Errorf("failed to connect to mikrotik: %w", err)
	}
	defer conn.Close()

	comment := fmt.Sprintf("OneBit-Radius NAT: %s", poolName)
	reply, err := conn.RunArgs([]string{"/ip/firewall/nat/print", "?comment=" + comment})
	if err != nil {
		return fmt.Errorf("mikrotik nat find error: %w", err)
	}

	for _, re := range reply.Re {
		id := re.Map[".id"]
		if id != "" {
			_, _ = conn.RunArgs([]string{"/ip/firewall/nat/remove", "=.id=" + id})
		}
	}
	return nil
}

func (c *Client) AddPool(poolName, ranges string) error {
	conn, err := c.connect()
	if err != nil {
		return fmt.Errorf("failed to connect to mikrotik: %w", err)
	}
	defer conn.Close()

	reply, err := conn.RunArgs([]string{"/ip/pool/print", "?name=" + poolName})
	if err != nil {
		return fmt.Errorf("mikrotik pool print error: %w", err)
	}

	if len(reply.Re) == 0 {
		_, err = conn.RunArgs([]string{
			"/ip/pool/add",
			"=name=" + poolName,
			"=ranges=" + ranges,
		})
		if err != nil {
			return fmt.Errorf("mikrotik pool add error: %w", err)
		}
	} else {
		id := reply.Re[0].Map[".id"]
		_, err = conn.RunArgs([]string{
			"/ip/pool/set",
			"=.id=" + id,
			"=ranges=" + ranges,
		})
		if err != nil {
			return fmt.Errorf("mikrotik pool update error: %w", err)
		}
	}
	return nil
}

func (c *Client) UpdatePool(oldPoolName, newPoolName, ranges string) error {
	conn, err := c.connect()
	if err != nil {
		return fmt.Errorf("failed to connect to mikrotik: %w", err)
	}
	defer conn.Close()

	reply, err := conn.RunArgs([]string{"/ip/pool/print", "?name=" + oldPoolName})
	if err != nil {
		return fmt.Errorf("mikrotik pool find error: %w", err)
	}

	if len(reply.Re) == 0 {
		return c.AddPool(newPoolName, ranges)
	}

	id := reply.Re[0].Map[".id"]
	_, err = conn.RunArgs([]string{
		"/ip/pool/set",
		"=.id=" + id,
		"=name=" + newPoolName,
		"=ranges=" + ranges,
	})
	if err != nil {
		return fmt.Errorf("mikrotik pool update error: %w", err)
	}
	return nil
}

func (c *Client) RemovePool(poolName string) error {
	conn, err := c.connect()
	if err != nil {
		return fmt.Errorf("failed to connect to mikrotik: %w", err)
	}
	defer conn.Close()

	reply, err := conn.RunArgs([]string{"/ip/pool/print", "?name=" + poolName})
	if err != nil {
		return fmt.Errorf("mikrotik pool find error: %w", err)
	}

	for _, re := range reply.Re {
		id := re.Map[".id"]
		if id != "" {
			_, _ = conn.RunArgs([]string{"/ip/pool/remove", "=.id=" + id})
		}
	}
	return nil
}

