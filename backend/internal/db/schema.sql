CREATE TABLE IF NOT EXISTS pppoe_profiles (
    id BIGSERIAL PRIMARY KEY,
    name TEXT NOT NULL UNIQUE,
    price NUMERIC(10,2) DEFAULT 0,
    local_address TEXT NOT NULL,
    remote_pool TEXT NOT NULL,
    rate_limit TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'Active',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS ip_pools (
    id BIGSERIAL PRIMARY KEY,
    name TEXT NOT NULL UNIQUE,
    gateway TEXT,
    range_start TEXT NOT NULL,
    range_end TEXT NOT NULL,
    total_ip INT NOT NULL DEFAULT 0,
    used INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

ALTER TABLE ip_pools ADD COLUMN IF NOT EXISTS gateway TEXT;

CREATE TABLE IF NOT EXISTS pppoe_users (
    id BIGSERIAL PRIMARY KEY,
    username TEXT NOT NULL UNIQUE,
    password TEXT NOT NULL,
    profile_id BIGINT REFERENCES pppoe_profiles(id) ON DELETE SET NULL,
    ip_address TEXT,
    status TEXT NOT NULL DEFAULT 'Offline',
    enabled BOOLEAN NOT NULL DEFAULT true,
    last_login TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

ALTER TABLE pppoe_users ADD COLUMN IF NOT EXISTS enabled BOOLEAN NOT NULL DEFAULT true;
ALTER TABLE pppoe_users ADD COLUMN IF NOT EXISTS framed_ip_address TEXT;
ALTER TABLE pppoe_users ADD COLUMN IF NOT EXISTS acct_session_id TEXT;
ALTER TABLE pppoe_users ADD COLUMN IF NOT EXISTS last_interim_update TIMESTAMPTZ;

CREATE TABLE IF NOT EXISTS nas (
    id BIGSERIAL PRIMARY KEY,
    name TEXT NOT NULL UNIQUE,
    ip_address TEXT NOT NULL UNIQUE,
    type TEXT NOT NULL DEFAULT 'Mikrotik',
    secret TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'Offline',
    enabled BOOLEAN NOT NULL DEFAULT true,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

ALTER TABLE nas ADD COLUMN IF NOT EXISTS enabled BOOLEAN NOT NULL DEFAULT true;
ALTER TABLE nas ADD COLUMN IF NOT EXISTS api_username TEXT;
ALTER TABLE nas ADD COLUMN IF NOT EXISTS api_password TEXT;
ALTER TABLE nas ADD COLUMN IF NOT EXISTS api_port INT NOT NULL DEFAULT 8728;

ALTER TABLE pppoe_profiles ADD COLUMN IF NOT EXISTS nas_id BIGINT REFERENCES nas(id);

CREATE TABLE IF NOT EXISTS tenants (
    id BIGSERIAL PRIMARY KEY,
    name TEXT NOT NULL UNIQUE,
    status TEXT NOT NULL DEFAULT 'Active',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

INSERT INTO tenants (name) VALUES ('Default Tenant') ON CONFLICT (name) DO NOTHING;

CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TABLE IF NOT EXISTS admin_users (
    id BIGSERIAL PRIMARY KEY,
    username TEXT NOT NULL,
    email TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    role TEXT NOT NULL CHECK (role IN ('superadmin','tenant_admin','operator','viewer')),
    tenant_id BIGINT REFERENCES tenants(id),
    enabled BOOLEAN NOT NULL DEFAULT true,
    must_change_password BOOLEAN NOT NULL DEFAULT false,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT admin_users_superadmin_no_tenant CHECK ((role = 'superadmin') = (tenant_id IS NULL))
);

CREATE UNIQUE INDEX IF NOT EXISTS admin_users_tenant_username_uidx ON admin_users (tenant_id, username);
CREATE UNIQUE INDEX IF NOT EXISTS admin_users_username_super_uidx ON admin_users (username) WHERE tenant_id IS NULL;

INSERT INTO admin_users (username, email, password_hash, role, tenant_id, must_change_password)
SELECT 'superadmin', 'superadmin@example.local', crypt('ChangeMe123!', gen_salt('bf', 10)), 'superadmin', NULL, true
WHERE NOT EXISTS (SELECT 1 FROM admin_users WHERE username = 'superadmin' AND tenant_id IS NULL);

-- tenant_id on existing tables: add nullable -> backfill to Default Tenant -> enforce NOT NULL
ALTER TABLE nas ADD COLUMN IF NOT EXISTS tenant_id BIGINT REFERENCES tenants(id);
UPDATE nas SET tenant_id = (SELECT id FROM tenants WHERE name = 'Default Tenant') WHERE tenant_id IS NULL;
ALTER TABLE nas ALTER COLUMN tenant_id SET NOT NULL;
ALTER TABLE nas DROP CONSTRAINT IF EXISTS nas_name_key;
CREATE UNIQUE INDEX IF NOT EXISTS nas_tenant_name_uidx ON nas (tenant_id, name);
-- nas.ip_address stays globally UNIQUE (nas_ip_address_key) - RADIUS packets carry no tenant id,
-- the source IP is the only per-packet disambiguator goradius has.

ALTER TABLE pppoe_users ADD COLUMN IF NOT EXISTS tenant_id BIGINT REFERENCES tenants(id);
UPDATE pppoe_users SET tenant_id = (SELECT id FROM tenants WHERE name = 'Default Tenant') WHERE tenant_id IS NULL;
ALTER TABLE pppoe_users ALTER COLUMN tenant_id SET NOT NULL;
ALTER TABLE pppoe_users DROP CONSTRAINT IF EXISTS pppoe_users_username_key;
CREATE UNIQUE INDEX IF NOT EXISTS pppoe_users_tenant_username_uidx ON pppoe_users (tenant_id, username);

-- Customer details
ALTER TABLE pppoe_users ADD COLUMN IF NOT EXISTS full_name TEXT;
ALTER TABLE pppoe_users ADD COLUMN IF NOT EXISTS email TEXT;
ALTER TABLE pppoe_users ADD COLUMN IF NOT EXISTS phone_number TEXT;
ALTER TABLE pppoe_users ADD COLUMN IF NOT EXISTS address TEXT;

-- Tenant global settings
ALTER TABLE tenants ADD COLUMN IF NOT EXISTS global_pppoe_password TEXT;

ALTER TABLE pppoe_profiles ADD COLUMN IF NOT EXISTS tenant_id BIGINT REFERENCES tenants(id);
UPDATE pppoe_profiles SET tenant_id = (SELECT id FROM tenants WHERE name = 'Default Tenant') WHERE tenant_id IS NULL;
ALTER TABLE pppoe_profiles ALTER COLUMN tenant_id SET NOT NULL;
ALTER TABLE pppoe_profiles DROP CONSTRAINT IF EXISTS pppoe_profiles_name_key;
CREATE UNIQUE INDEX IF NOT EXISTS pppoe_profiles_tenant_name_uidx ON pppoe_profiles (tenant_id, name);

ALTER TABLE ip_pools ADD COLUMN IF NOT EXISTS tenant_id BIGINT REFERENCES tenants(id);
UPDATE ip_pools SET tenant_id = (SELECT id FROM tenants WHERE name = 'Default Tenant') WHERE tenant_id IS NULL;
ALTER TABLE ip_pools ALTER COLUMN tenant_id SET NOT NULL;
ALTER TABLE ip_pools DROP CONSTRAINT IF EXISTS ip_pools_name_key;
CREATE UNIQUE INDEX IF NOT EXISTS ip_pools_tenant_name_uidx ON ip_pools (tenant_id, name);

ALTER TABLE pppoe_profiles ADD COLUMN IF NOT EXISTS price NUMERIC(10,2) DEFAULT 0;

CREATE TABLE IF NOT EXISTS hotspot_profiles (
    id BIGSERIAL PRIMARY KEY,
    name TEXT NOT NULL,
    price NUMERIC(10,2) DEFAULT 0,
    rate_limit TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'Active',
    nas_id BIGINT REFERENCES nas(id),
    tenant_id BIGINT REFERENCES tenants(id) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS hotspot_profiles_tenant_name_uidx ON hotspot_profiles (tenant_id, name);

ALTER TABLE hotspot_profiles ADD COLUMN IF NOT EXISTS validity_seconds INT NOT NULL DEFAULT 86400;
ALTER TABLE hotspot_profiles ADD COLUMN IF NOT EXISTS shared_users INT NOT NULL DEFAULT 1;
ALTER TABLE hotspot_profiles ADD COLUMN IF NOT EXISTS quota_bytes BIGINT DEFAULT 0;

CREATE TABLE IF NOT EXISTS hotspot_vouchers (
    id BIGSERIAL PRIMARY KEY,
    code TEXT NOT NULL,
    password TEXT NOT NULL,
    profile_id BIGINT REFERENCES hotspot_profiles(id) ON DELETE CASCADE NOT NULL,
    batch_id TEXT NOT NULL DEFAULT '',
    price NUMERIC(10,2) NOT NULL DEFAULT 0,
    status TEXT NOT NULL DEFAULT 'NEW',
    first_login TIMESTAMPTZ,
    last_login TIMESTAMPTZ,
    expires_at TIMESTAMPTZ,
    uptime_used BIGINT NOT NULL DEFAULT 0,
    bytes_in BIGINT NOT NULL DEFAULT 0,
    bytes_out BIGINT NOT NULL DEFAULT 0,
    tenant_id BIGINT REFERENCES tenants(id) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS hotspot_vouchers_tenant_code_uidx ON hotspot_vouchers (tenant_id, code);
CREATE INDEX IF NOT EXISTS idx_hotspot_vouchers_batch ON hotspot_vouchers(tenant_id, batch_id);
CREATE INDEX IF NOT EXISTS idx_hotspot_vouchers_status ON hotspot_vouchers(tenant_id, status);
CREATE INDEX IF NOT EXISTS idx_hotspot_vouchers_expires ON hotspot_vouchers(expires_at);

-- Billing & Isolasi Otomatis additions
ALTER TABLE pppoe_users ADD COLUMN IF NOT EXISTS customer_status TEXT NOT NULL DEFAULT 'Active';
ALTER TABLE pppoe_users ADD COLUMN IF NOT EXISTS billing_due_day INT NOT NULL DEFAULT 1;
ALTER TABLE pppoe_users ADD COLUMN IF NOT EXISTS auto_isolate BOOLEAN NOT NULL DEFAULT true;
ALTER TABLE pppoe_users ADD COLUMN IF NOT EXISTS activated_at TIMESTAMPTZ NOT NULL DEFAULT now();

ALTER TABLE tenants ADD COLUMN IF NOT EXISTS auto_isolir_enabled BOOLEAN NOT NULL DEFAULT true;
ALTER TABLE tenants ADD COLUMN IF NOT EXISTS isolir_grace_days INT NOT NULL DEFAULT 0;
ALTER TABLE pppoe_profiles ADD COLUMN IF NOT EXISTS isolir_profile_id BIGINT REFERENCES pppoe_profiles(id);

CREATE TABLE IF NOT EXISTS invoices (
    id BIGSERIAL PRIMARY KEY,
    invoice_number TEXT NOT NULL UNIQUE,
    tenant_id BIGINT REFERENCES tenants(id) NOT NULL,
    user_id BIGINT REFERENCES pppoe_users(id) ON DELETE CASCADE NOT NULL,
    profile_id BIGINT REFERENCES pppoe_profiles(id),
    amount NUMERIC(12,2) NOT NULL DEFAULT 0,
    status TEXT NOT NULL DEFAULT 'UNPAID',
    period_start DATE NOT NULL,
    period_end DATE NOT NULL,
    due_date DATE NOT NULL,
    paid_at TIMESTAMPTZ,
    payment_method TEXT,
    payment_reference TEXT,
    notes TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_invoices_tenant_status ON invoices(tenant_id, status);
CREATE INDEX IF NOT EXISTS idx_invoices_user ON invoices(user_id);
CREATE INDEX IF NOT EXISTS idx_invoices_due_date ON invoices(due_date);

-- RADIUS Accounting (radacct)
CREATE TABLE IF NOT EXISTS radacct (
    radacctid BIGSERIAL PRIMARY KEY,
    acctsessionid TEXT NOT NULL,
    acctuniqueid TEXT NOT NULL,
    username TEXT NOT NULL,
    realm TEXT DEFAULT '',
    nasipaddress TEXT NOT NULL,
    nasportid TEXT,
    nasporttype TEXT,
    acctstarttime TIMESTAMPTZ,
    acctupdatetime TIMESTAMPTZ,
    acctstoptime TIMESTAMPTZ,
    acctinterval INT,
    acctsessiontime BIGINT DEFAULT 0,
    acctauthentic TEXT,
    connectinfo_start TEXT,
    connectinfo_stop TEXT,
    acctinputoctets BIGINT DEFAULT 0,
    acctoutputoctets BIGINT DEFAULT 0,
    calledstationid TEXT,
    callingstationid TEXT,
    acctterminatecause TEXT,
    servicetype TEXT,
    framedprotocol TEXT,
    framedipaddress TEXT,
    tenant_id BIGINT NOT NULL REFERENCES tenants(id)
);
CREATE INDEX IF NOT EXISTS idx_radacct_session ON radacct(acctsessionid);
CREATE INDEX IF NOT EXISTS idx_radacct_starttime ON radacct(acctstarttime);
CREATE INDEX IF NOT EXISTS idx_radacct_active ON radacct(tenant_id, acctstoptime);

-- Payment Gateway Integration
ALTER TABLE invoices ADD COLUMN IF NOT EXISTS pg_provider TEXT;
ALTER TABLE invoices ADD COLUMN IF NOT EXISTS pg_reference TEXT;
ALTER TABLE invoices ADD COLUMN IF NOT EXISTS pg_pay_code TEXT;
ALTER TABLE invoices ADD COLUMN IF NOT EXISTS pg_checkout_url TEXT;
ALTER TABLE invoices ADD COLUMN IF NOT EXISTS pg_fee NUMERIC(12,2) DEFAULT 0;
ALTER TABLE invoices ADD COLUMN IF NOT EXISTS pg_total_amount NUMERIC(12,2) DEFAULT 0;
ALTER TABLE invoices ADD COLUMN IF NOT EXISTS pg_expired_at TIMESTAMPTZ;

CREATE TABLE IF NOT EXISTS payment_gateway_configs (
    id BIGSERIAL PRIMARY KEY,
    tenant_id BIGINT REFERENCES tenants(id) NOT NULL,
    provider TEXT NOT NULL, -- 'tripay', 'midtrans', 'xendit', 'duitku'
    is_active BOOLEAN NOT NULL DEFAULT false,
    is_production BOOLEAN NOT NULL DEFAULT false,
    merchant_code TEXT NOT NULL DEFAULT '',
    api_key TEXT NOT NULL DEFAULT '',
    private_key TEXT NOT NULL DEFAULT '',
    client_key TEXT NOT NULL DEFAULT '',
    fee_borne_by TEXT NOT NULL DEFAULT 'customer', -- 'customer', 'merchant'
    callback_token TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS payment_gateway_configs_tenant_provider_uidx ON payment_gateway_configs (tenant_id, provider);

ALTER TABLE ip_pools ADD COLUMN IF NOT EXISTS nas_id BIGINT REFERENCES nas(id);
ALTER TABLE tenants ADD COLUMN IF NOT EXISTS isolir_pool TEXT;
ALTER TABLE tenants ADD COLUMN IF NOT EXISTS portal_server_ip TEXT;





-- Tenant profile / branding
ALTER TABLE tenants ADD COLUMN IF NOT EXISTS brand_name TEXT;
ALTER TABLE tenants ADD COLUMN IF NOT EXISTS logo TEXT;
ALTER TABLE tenants ADD COLUMN IF NOT EXISTS address TEXT;
ALTER TABLE tenants ADD COLUMN IF NOT EXISTS city TEXT;
ALTER TABLE tenants ADD COLUMN IF NOT EXISTS phone TEXT;
ALTER TABLE tenants ADD COLUMN IF NOT EXISTS email TEXT;
ALTER TABLE tenants ADD COLUMN IF NOT EXISTS website TEXT;
ALTER TABLE tenants ADD COLUMN IF NOT EXISTS tax_id TEXT;

-- PPN / Tax settings on tenant & invoice breakdown
ALTER TABLE tenants ADD COLUMN IF NOT EXISTS ppn_enabled BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE tenants ADD COLUMN IF NOT EXISTS ppn_rate NUMERIC(5,2) NOT NULL DEFAULT 11.00;

ALTER TABLE invoices ADD COLUMN IF NOT EXISTS subtotal NUMERIC(12,2) NOT NULL DEFAULT 0;
ALTER TABLE invoices ADD COLUMN IF NOT EXISTS ppn_rate NUMERIC(5,2) NOT NULL DEFAULT 0;
ALTER TABLE invoices ADD COLUMN IF NOT EXISTS ppn_amount NUMERIC(12,2) NOT NULL DEFAULT 0;
UPDATE invoices SET subtotal = amount WHERE subtotal = 0 AND amount > 0;

-- WhatsApp invoice notifications (GoWA multi-device; one device per tenant)
-- source: 'auto' = generated by the anniversary scheduler (auto-queued H-N),
-- 'manual' = created by an admin (sent only via the "Kirim WA" button).
-- Existing rows default to 'manual' so enabling WhatsApp never blasts old invoices.
ALTER TABLE invoices ADD COLUMN IF NOT EXISTS source TEXT NOT NULL DEFAULT 'manual';

CREATE TABLE IF NOT EXISTS tenant_whatsapp (
    tenant_id BIGINT PRIMARY KEY REFERENCES tenants(id),
    device_id TEXT NOT NULL UNIQUE,
    enabled BOOLEAN NOT NULL DEFAULT false,
    status TEXT NOT NULL DEFAULT 'disconnected', -- connected | reconnecting | disconnected
    phone TEXT,
    last_error TEXT,
    next_send_at TIMESTAMPTZ NOT NULL DEFAULT now(), -- rate-limit slot: earliest time the next message may go out
    consecutive_failures INT NOT NULL DEFAULT 0,
    last_checked_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS wa_outbox (
    id BIGSERIAL PRIMARY KEY,
    tenant_id BIGINT NOT NULL REFERENCES tenants(id),
    invoice_id BIGINT REFERENCES invoices(id) ON DELETE CASCADE,
    source TEXT NOT NULL,                     -- auto | manual
    status TEXT NOT NULL DEFAULT 'pending',   -- pending | sending | sent | failed | skipped
    phone TEXT,
    attempts INT NOT NULL DEFAULT 0,
    next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    sent_at TIMESTAMPTZ,
    message_id TEXT,
    last_error TEXT,
    created_by BIGINT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
-- An auto invoice is queued at most once, ever.
CREATE UNIQUE INDEX IF NOT EXISTS wa_outbox_auto_invoice_uidx ON wa_outbox(invoice_id) WHERE source = 'auto';
-- Never two in-flight messages for the same invoice (guards double-clicks on "Kirim WA").
CREATE UNIQUE INDEX IF NOT EXISTS wa_outbox_active_invoice_uidx ON wa_outbox(invoice_id) WHERE status IN ('pending', 'sending');
CREATE INDEX IF NOT EXISTS idx_wa_outbox_tenant_status ON wa_outbox(tenant_id, status, next_attempt_at);
CREATE INDEX IF NOT EXISTS idx_wa_outbox_tenant_sent ON wa_outbox(tenant_id, sent_at);
-- Per-tenant override of WA_SEND_WINDOW_ENABLED (superadmin only). NULL = follow env.
ALTER TABLE tenant_whatsapp ADD COLUMN IF NOT EXISTS send_window_enabled BOOLEAN;


-- ============================================================================
-- TUNNEL MODULE (from BitTunnel)
-- ============================================================================

CREATE TABLE IF NOT EXISTS tunnel_servers (
    id              BIGSERIAL PRIMARY KEY,
    name            TEXT NOT NULL UNIQUE,
    host            TEXT NOT NULL,
    api_port        INT NOT NULL DEFAULT 8729,
    api_tls         BOOLEAN NOT NULL DEFAULT TRUE,
    tls_skip_verify BOOLEAN NOT NULL DEFAULT TRUE,
    username        TEXT NOT NULL,
    password_enc    TEXT NOT NULL,
    public_address  TEXT NOT NULL,
    vpn_pool        TEXT NOT NULL,
    local_address   TEXT NOT NULL,
    default_profile TEXT NOT NULL DEFAULT 'default',
    wg_interface    TEXT NOT NULL DEFAULT '',
    location        TEXT NOT NULL DEFAULT '',
    public_enabled  BOOLEAN NOT NULL DEFAULT TRUE,
    sell_types      TEXT[] NOT NULL DEFAULT '{l2tp,sstp,ovpn,wireguard,pptp}',
    forward_start   INT NOT NULL DEFAULT 10000,
    forward_end     INT NOT NULL DEFAULT 20000,
    notes           TEXT NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS tunnel_vpn_accounts (
    id                 BIGSERIAL PRIMARY KEY,
    tenant_id          BIGINT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    server_id          BIGINT NOT NULL REFERENCES tunnel_servers(id) ON DELETE RESTRICT,
    nas_id             BIGINT REFERENCES nas(id) ON DELETE SET NULL,
    customer           TEXT NOT NULL,
    username           TEXT NOT NULL,
    type               TEXT NOT NULL CHECK (type IN ('l2tp', 'sstp', 'ovpn', 'pptp', 'wireguard')),
    password_enc       TEXT NOT NULL DEFAULT '',
    tunnel_ip          TEXT NOT NULL,
    profile            TEXT NOT NULL DEFAULT '',
    wg_public_key      TEXT NOT NULL DEFAULT '',
    wg_private_key_enc TEXT NOT NULL DEFAULT '',
    disabled           BOOLEAN NOT NULL DEFAULT FALSE,
    notes              TEXT NOT NULL DEFAULT '',
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (server_id, username),
    UNIQUE (server_id, tunnel_ip)
);
CREATE INDEX IF NOT EXISTS tunnel_vpn_accounts_tenant_idx ON tunnel_vpn_accounts (tenant_id);

CREATE TABLE IF NOT EXISTS tunnel_port_forwards (
    id             BIGSERIAL PRIMARY KEY,
    tenant_id      BIGINT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    vpn_account_id BIGINT NOT NULL REFERENCES tunnel_vpn_accounts(id) ON DELETE CASCADE,
    server_id      BIGINT NOT NULL REFERENCES tunnel_servers(id) ON DELETE RESTRICT,
    name           TEXT NOT NULL,
    protocol       TEXT NOT NULL CHECK (protocol IN ('tcp', 'udp')),
    public_port    INT NOT NULL CHECK (public_port BETWEEN 1 AND 65535),
    target_port    INT NOT NULL CHECK (target_port BETWEEN 1 AND 65535),
    disabled       BOOLEAN NOT NULL DEFAULT FALSE,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (server_id, public_port)
);
CREATE INDEX IF NOT EXISTS tunnel_port_forwards_tenant_idx ON tunnel_port_forwards (tenant_id);
CREATE INDEX IF NOT EXISTS tunnel_port_forwards_account_idx ON tunnel_port_forwards (vpn_account_id);

-- ============================================================================
-- OLT & FTTX MANAGEMENT MODULE (from Smart-FTTx, tenant-scoped)
-- ============================================================================

CREATE TABLE IF NOT EXISTS regions (
    id        BIGSERIAL PRIMARY KEY,
    tenant_id BIGINT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    name      TEXT NOT NULL,
    UNIQUE (tenant_id, name)
);

CREATE TABLE IF NOT EXISTS cities (
    id        BIGSERIAL PRIMARY KEY,
    region_id BIGINT NOT NULL REFERENCES regions(id) ON DELETE RESTRICT,
    name      TEXT NOT NULL,
    lat       DOUBLE PRECISION,
    lng       DOUBLE PRECISION,
    UNIQUE (region_id, name)
);

CREATE TABLE IF NOT EXISTS pops (
    id      BIGSERIAL PRIMARY KEY,
    city_id BIGINT NOT NULL REFERENCES cities(id) ON DELETE RESTRICT,
    name    TEXT NOT NULL,
    UNIQUE (city_id, name)
);

CREATE TABLE IF NOT EXISTS olts (
    id                     BIGSERIAL PRIMARY KEY,
    tenant_id              BIGINT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    name                   TEXT NOT NULL,
    vendor                 TEXT NOT NULL,
    ip                     TEXT NOT NULL,
    telnet_port            INTEGER NOT NULL DEFAULT 23 CHECK (telnet_port BETWEEN 1 AND 65535),
    username               TEXT NOT NULL,
    password_enc           BYTEA NOT NULL,
    snmp_community_enc     BYTEA,
    pop_id                 BIGINT REFERENCES pops(id) ON DELETE SET NULL,
    last_polled_at         TIMESTAMPTZ,
    last_poll_error        TEXT,
    polling_since          TIMESTAMPTZ,
    next_poll_at           TIMESTAMPTZ,
    clock_skew_seconds     BIGINT,
    clock_checked_at       TIMESTAMPTZ,
    profiles_synced_at     TIMESTAMPTZ,
    profiles_sync_error    TEXT NOT NULL DEFAULT '',
    profiles_syncing_since TIMESTAMPTZ,
    created_at             TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at             TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, name),
    UNIQUE (tenant_id, ip, telnet_port)
);
CREATE INDEX IF NOT EXISTS olts_tenant_idx ON olts (tenant_id);

CREATE TABLE IF NOT EXISTS onus (
    olt_id           BIGINT NOT NULL REFERENCES olts(id) ON DELETE CASCADE,
    pon_port         TEXT NOT NULL,
    onu_id           INTEGER NOT NULL,
    serial           TEXT NOT NULL DEFAULT '',
    status           TEXT NOT NULL CHECK (status IN ('online', 'offline', 'unknown')),
    last_down_reason TEXT NOT NULL DEFAULT '',
    raw_state        TEXT NOT NULL DEFAULT '',
    device_type      TEXT NOT NULL DEFAULT '',
    description      TEXT NOT NULL DEFAULT '',
    pppoe_username   TEXT NOT NULL DEFAULT '',
    distance_m       INTEGER,
    last_login_at    TEXT NOT NULL DEFAULT '',
    last_down_at     TEXT NOT NULL DEFAULT '',
    offline_since    TIMESTAMPTZ,
    temperature_c    DOUBLE PRECISION,
    voltage_mv       DOUBLE PRECISION,
    bias_ma          DOUBLE PRECISION,
    tx_power_dbm     DOUBLE PRECISION,
    rx_power_dbm     DOUBLE PRECISION,
    config_read_at   TIMESTAMPTZ,
    client_name      TEXT NOT NULL DEFAULT '',
    search_text      TEXT NOT NULL DEFAULT '',
    pon_key          TEXT NOT NULL DEFAULT '',
    fetched_at       TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (olt_id, pon_port, onu_id)
);
CREATE INDEX IF NOT EXISTS onus_page_idx ON onus (olt_id, pon_key COLLATE "C", onu_id);
CREATE INDEX IF NOT EXISTS onus_offline_since_idx ON onus (offline_since) WHERE status = 'offline';
CREATE INDEX IF NOT EXISTS onus_serial_idx ON onus (serial);

CREATE TABLE IF NOT EXISTS onu_locations (
    tenant_id  BIGINT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    serial     TEXT NOT NULL,
    pop_id     BIGINT NOT NULL REFERENCES pops(id) ON DELETE RESTRICT,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (tenant_id, serial)
);
CREATE INDEX IF NOT EXISTS onu_locations_pop_id_idx ON onu_locations (pop_id);

CREATE TABLE IF NOT EXISTS onu_transceiver_history (
    id            BIGSERIAL PRIMARY KEY,
    olt_id        BIGINT NOT NULL REFERENCES olts(id) ON DELETE CASCADE,
    pon_port      TEXT NOT NULL,
    onu_id        INT NOT NULL,
    recorded_at   TIMESTAMPTZ NOT NULL,
    temperature_c DOUBLE PRECISION,
    voltage_mv    DOUBLE PRECISION,
    bias_ma       DOUBLE PRECISION,
    tx_power_dbm  DOUBLE PRECISION,
    rx_power_dbm  DOUBLE PRECISION
);
CREATE INDEX IF NOT EXISTS onu_transceiver_history_lookup_idx
    ON onu_transceiver_history(olt_id, pon_port, onu_id, recorded_at DESC);

CREATE TABLE IF NOT EXISTS illegal_onus (
    olt_id        BIGINT NOT NULL REFERENCES olts(id) ON DELETE CASCADE,
    pon_port      TEXT NOT NULL,
    serial        TEXT NOT NULL,
    loid          TEXT NOT NULL DEFAULT '',
    registered_at TEXT NOT NULL DEFAULT '',
    first_seen_at TIMESTAMPTZ NOT NULL,
    last_seen_at  TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (olt_id, pon_port, serial)
);

CREATE TABLE IF NOT EXISTS olt_templates (
    id                    BIGSERIAL PRIMARY KEY,
    slug                  TEXT NOT NULL UNIQUE,
    name                  TEXT NOT NULL,
    driver                TEXT NOT NULL DEFAULT 'raisecom',
    need_enable           BOOLEAN NOT NULL DEFAULT true,
    cmd_online            TEXT NOT NULL DEFAULT '',
    cmd_creation          TEXT NOT NULL DEFAULT '',
    cmd_description       TEXT NOT NULL DEFAULT '',
    cmd_transceiver       TEXT NOT NULL DEFAULT '',
    cmd_onu_config        TEXT NOT NULL DEFAULT '',
    cmd_illegal_onu       TEXT NOT NULL DEFAULT '',
    cmd_clock             TEXT NOT NULL DEFAULT '',
    cmd_config            TEXT NOT NULL DEFAULT 'config',
    cmd_interface         TEXT NOT NULL DEFAULT 'interface gpon-olt {port}',
    cmd_delete_onu        TEXT NOT NULL DEFAULT 'no create gpon-onu {onu_id}',
    cmd_exit              TEXT NOT NULL DEFAULT 'exit',
    cmd_end               TEXT NOT NULL DEFAULT 'end',
    online_header_re      TEXT NOT NULL DEFAULT '',
    online_row_re         TEXT NOT NULL DEFAULT '',
    creation_header_re    TEXT NOT NULL DEFAULT '',
    creation_row_re       TEXT NOT NULL DEFAULT '',
    description_header_re TEXT NOT NULL DEFAULT '',
    description_row_re    TEXT NOT NULL DEFAULT '',
    transceiver_header_re TEXT NOT NULL DEFAULT '',
    transceiver_row_re    TEXT NOT NULL DEFAULT '',
    pppoe_username_re     TEXT NOT NULL DEFAULT '',
    cli_error_re          TEXT NOT NULL DEFAULT '',
    cli_info_re           TEXT NOT NULL DEFAULT '',
    is_builtin            BOOLEAN NOT NULL DEFAULT false,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at            TIMESTAMPTZ NOT NULL DEFAULT now()
);

ALTER TABLE olt_templates ADD COLUMN IF NOT EXISTS cmd_onu_config TEXT NOT NULL DEFAULT '';
ALTER TABLE olt_templates ADD COLUMN IF NOT EXISTS pppoe_username_re TEXT NOT NULL DEFAULT '';

INSERT INTO olt_templates (
    slug, name, driver, need_enable,
    cmd_online, cmd_creation, cmd_description, cmd_transceiver, cmd_illegal_onu, cmd_clock,
    cmd_config, cmd_interface, cmd_delete_onu, cmd_exit, cmd_end,
    online_header_re, online_row_re,
    creation_header_re, creation_row_re,
    description_header_re, description_row_re,
    transceiver_header_re, transceiver_row_re,
    cli_error_re, cli_info_re,
    is_builtin
) VALUES (
    'raisecom',
    'Raisecom',
    'raisecom',
    true,
    'show interface gpon-onu online-information',
    'show interface gpon-onu creation-information',
    'show interface gpon-onu description',
    'show gpon-onu transceiver',
    'show interface gpon-olt illegal-onu',
    'show clock',
    'config',
    'interface gpon-olt {port}',
    'no create gpon-onu {onu_id}',
    'exit',
    'end',
    '(?i)^ONU\s*ID\s+State\s+Distance',
    '^(\d+(?:/\d+)+)\s+(\S+)(?:\s+(\d+|-+))?(?:\s+(\d{4}-\d{2}-\d{2},\d{2}:\d{2}:\d{2}|-+))?(?:\s+(\d{4}-\d{2}-\d{2},\d{2}:\d{2}:\d{2}|-+))?(?:\s+(.*))?$',
    '(?i)^ONU\s*ID\s+SN\s+(?:OnuType\s+)?Device\s*Type',
    '^(\d+(?:/\d+)+)\s+(\S+)\s+(.*?)\s*\d{4}-\d{2}-\d{2},\d{2}:\d{2}:\d{2}\s+(?:\S+\s+)?\d+\s+\S+\s+\d+\s+\S+(?:\s+(.*))?$',
    '(?i)^ONU\s*ID\s+Description',
    '^(\d+(?:/\d+)+)\s+(.*)$',
    '(?i)^ONU\s*ID\s+Temp',
    '^(\d+(?:/\d+)+)\s+(\S+)\s+(\S+)\s+(\S+)\s+(\S+)\s+(\S+)$',
    '(?i)error|invalid|unknown|incomplete|ambiguous|fail|not exist|denied|\^|^\s*%',
    '(?i)enter configuration node',
    true
) ON CONFLICT (slug) DO NOTHING;

CREATE TABLE IF NOT EXISTS olt_profiles (
    olt_id     BIGINT NOT NULL REFERENCES olts(id) ON DELETE CASCADE,
    kind       TEXT NOT NULL,
    profile_id INT NOT NULL,
    name       TEXT NOT NULL DEFAULT '',
    vlans      INT[] NOT NULL DEFAULT '{}',
    iphosts    JSONB NOT NULL DEFAULT '[]',
    tr069      BOOLEAN NOT NULL DEFAULT false,
    config     TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (olt_id, kind, profile_id)
);

CREATE TABLE IF NOT EXISTS profile_sync_requests (
    olt_id       BIGINT PRIMARY KEY REFERENCES olts(id) ON DELETE CASCADE,
    requested_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS poll_requests (
    olt_id       BIGINT PRIMARY KEY REFERENCES olts(id) ON DELETE CASCADE,
    requested_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS onu_activations (
    id                 BIGSERIAL PRIMARY KEY,
    tenant_id          BIGINT REFERENCES tenants(id) ON DELETE CASCADE,
    olt_id             BIGINT REFERENCES olts(id) ON DELETE SET NULL,
    olt_name           TEXT NOT NULL,
    pon_port           TEXT NOT NULL,
    serial             TEXT NOT NULL,
    onu_id             INT NOT NULL DEFAULT 0,
    line_profile       INT NOT NULL,
    service_profile    INT NOT NULL,
    description        TEXT NOT NULL DEFAULT '',
    pppoe_username     TEXT NOT NULL DEFAULT '',
    pppoe_password_enc BYTEA,
    pppoe_iphost       INT NOT NULL DEFAULT 1,
    set_pppoe_mode     BOOLEAN NOT NULL DEFAULT true,
    save_config        BOOLEAN NOT NULL DEFAULT false,
    requested_by       TEXT NOT NULL,
    requested_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    status             TEXT NOT NULL DEFAULT 'pending',
    message            TEXT NOT NULL DEFAULT '',
    transcript         TEXT NOT NULL DEFAULT '',
    finished_at        TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS onu_activations_pending_idx ON onu_activations (id) WHERE status = 'pending';

CREATE TABLE IF NOT EXISTS cleanup_settings (
    tenant_id       BIGINT PRIMARY KEY REFERENCES tenants(id) ON DELETE CASCADE,
    enabled         BOOLEAN NOT NULL DEFAULT false,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by      TEXT NOT NULL DEFAULT '',
    last_run_at     TIMESTAMPTZ,
    last_run_status TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS cleanup_logs (
    id          BIGSERIAL PRIMARY KEY,
    tenant_id   BIGINT REFERENCES tenants(id) ON DELETE CASCADE,
    deleted_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_by  TEXT NOT NULL,
    olt_id      BIGINT REFERENCES olts(id) ON DELETE SET NULL,
    olt_name    TEXT NOT NULL,
    pon_port    TEXT NOT NULL,
    onu_id      INT NOT NULL,
    serial      TEXT NOT NULL DEFAULT '',
    description TEXT NOT NULL DEFAULT '',
    device_type TEXT NOT NULL DEFAULT '',
    category    TEXT NOT NULL DEFAULT '',
    status      TEXT NOT NULL,
    message     TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS cleanup_logs_deleted_at_idx ON cleanup_logs(deleted_at DESC, id DESC);

CREATE TABLE IF NOT EXISTS cleanup_jobs (
    id          TEXT PRIMARY KEY,
    tenant_id   BIGINT REFERENCES tenants(id) ON DELETE CASCADE,
    started_by  TEXT NOT NULL,
    started_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    finished_at TIMESTAMPTZ,
    status      TEXT NOT NULL,
    total       INT NOT NULL DEFAULT 0,
    processed   INT NOT NULL DEFAULT 0,
    deleted     INT NOT NULL DEFAULT 0,
    failed      INT NOT NULL DEFAULT 0,
    unverified  INT NOT NULL DEFAULT 0,
    error       TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS cleanup_job_items (
    id           BIGSERIAL PRIMARY KEY,
    job_id       TEXT NOT NULL REFERENCES cleanup_jobs(id) ON DELETE CASCADE,
    olt_id       BIGINT NOT NULL,
    pon_port     TEXT NOT NULL,
    onu_id       INT NOT NULL,
    serial       TEXT NOT NULL DEFAULT '',
    olt_name     TEXT NOT NULL DEFAULT '',
    description  TEXT NOT NULL DEFAULT '',
    device_type  TEXT NOT NULL DEFAULT '',
    category     TEXT NOT NULL DEFAULT '',
    status       TEXT NOT NULL DEFAULT 'pending',
    message      TEXT NOT NULL DEFAULT '',
    processed_at TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS cleanup_job_items_job_status_idx ON cleanup_job_items(job_id, status, id);

CREATE TABLE IF NOT EXISTS snmp_status (
    olt_id          BIGINT PRIMARY KEY REFERENCES olts(id) ON DELETE CASCADE,
    reachable       BOOLEAN NOT NULL,
    sys_name        TEXT NOT NULL DEFAULT '',
    sys_descr       TEXT NOT NULL DEFAULT '',
    sys_object_id   TEXT NOT NULL DEFAULT '',
    sys_location    TEXT NOT NULL DEFAULT '',
    uptime_seconds  BIGINT,
    error           TEXT,
    checked_at      TIMESTAMPTZ NOT NULL,
    last_success_at TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS snmp_interfaces (
    olt_id       BIGINT NOT NULL REFERENCES olts(id) ON DELETE CASCADE,
    if_index     BIGINT NOT NULL,
    name         TEXT NOT NULL,
    alias        TEXT NOT NULL DEFAULT '',
    admin_status TEXT NOT NULL,
    oper_status  TEXT NOT NULL,
    speed_mbps   BIGINT,
    in_bps       DOUBLE PRECISION,
    out_bps      DOUBLE PRECISION,
    in_errors    BIGINT,
    out_errors   BIGINT,
    logical      BOOLEAN NOT NULL DEFAULT false,
    collected_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (olt_id, if_index)
);

CREATE TABLE IF NOT EXISTS terminal_logs (
    id         BIGSERIAL PRIMARY KEY,
    tenant_id  BIGINT REFERENCES tenants(id) ON DELETE CASCADE,
    olt_id     BIGINT REFERENCES olts(id) ON DELETE SET NULL,
    olt_name   TEXT NOT NULL,
    username   TEXT NOT NULL,
    kind       TEXT NOT NULL CHECK (kind IN ('open', 'command', 'close')),
    text       TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS terminal_logs_olt_idx ON terminal_logs (olt_id, created_at DESC);

CREATE TABLE IF NOT EXISTS olt_daily_snapshots (
    snapshot_date    DATE NOT NULL,
    olt_id           BIGINT NOT NULL REFERENCES olts(id) ON DELETE CASCADE,
    city_id          BIGINT,
    region_id        BIGINT,
    city_name        TEXT NOT NULL DEFAULT '',
    region_name      TEXT NOT NULL DEFAULT '',
    onu_online       INT NOT NULL DEFAULT 0,
    onu_gangguan     INT NOT NULL DEFAULT 0,
    onu_over_60h     INT NOT NULL DEFAULT 0,
    cause_fiber_cut  INT NOT NULL DEFAULT 0,
    cause_dying_gasp INT NOT NULL DEFAULT 0,
    cause_other      INT NOT NULL DEFAULT 0,
    is_poll_ok       BOOLEAN NOT NULL,
    ntp_sync_ok      BOOLEAN,
    recorded_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (snapshot_date, olt_id)
);

-- ============================================================================
-- ACS (GENIEACS) TENANT OWNERSHIP MAPPING
-- ============================================================================

CREATE TABLE IF NOT EXISTS acs_device_tenants (
    device_id  TEXT PRIMARY KEY,
    tenant_id  BIGINT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    serial     TEXT NOT NULL DEFAULT '',
    claimed_by TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS acs_device_tenants_tenant_idx ON acs_device_tenants (tenant_id);
CREATE INDEX IF NOT EXISTS acs_device_tenants_serial_idx ON acs_device_tenants (serial);

INSERT INTO olt_templates (slug, name, driver, need_enable, cmd_online, cmd_creation, online_header_re, online_row_re, is_builtin)
VALUES (
    'cdata',
    'C-Data',
    'cdata',
    true,
    'show ont info all',
    '',
    '(?i)^F/S\s+P\s+',
    '^(?P<fs>\d+/\d+)\s+(?P<pon>\d+)\s+\S+\s+(?P<id>\d+)\s+(?P<sn>\S+)\s+\S+\s+(?P<state>\S+)\s+\S+\s+\S+\s+(?P<reason>\S+)(?:\s+(?P<desc>.*?))?\s*$',
    true
) ON CONFLICT (slug) DO NOTHING;

-- ============================================================================
-- NETWORK MAP: POP, ODP & CUSTOMER GEOLOCATION
-- ============================================================================

ALTER TABLE pops ADD COLUMN IF NOT EXISTS lat DOUBLE PRECISION;
ALTER TABLE pops ADD COLUMN IF NOT EXISTS lng DOUBLE PRECISION;

CREATE TABLE IF NOT EXISTS odps (
    id         BIGSERIAL PRIMARY KEY,
    tenant_id  BIGINT NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    pop_id     BIGINT REFERENCES pops(id) ON DELETE SET NULL,
    name       TEXT NOT NULL,
    capacity   INT NOT NULL DEFAULT 8 CHECK (capacity > 0),
    status     TEXT NOT NULL DEFAULT 'Active' CHECK (status IN ('Active', 'Maintenance', 'Full')),
    address    TEXT NOT NULL DEFAULT '',
    notes      TEXT NOT NULL DEFAULT '',
    lat        DOUBLE PRECISION,
    lng        DOUBLE PRECISION,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (tenant_id, name)
);
CREATE INDEX IF NOT EXISTS odps_tenant_idx ON odps (tenant_id);
CREATE INDEX IF NOT EXISTS odps_pop_idx ON odps (pop_id);

ALTER TABLE pppoe_users ADD COLUMN IF NOT EXISTS odp_id BIGINT REFERENCES odps(id) ON DELETE SET NULL;
ALTER TABLE pppoe_users ADD COLUMN IF NOT EXISTS lat DOUBLE PRECISION;
ALTER TABLE pppoe_users ADD COLUMN IF NOT EXISTS lng DOUBLE PRECISION;
CREATE INDEX IF NOT EXISTS idx_pppoe_users_odp ON pppoe_users (odp_id);

-- Rekap bulanan reseller (export Excel): pengaturan per tenant (nama ISP, reseller, bagi hasil, penandatangan).
ALTER TABLE tenants ADD COLUMN IF NOT EXISTS rekap_settings JSONB;

-- Satu instalasi = satu ISP; semua tenant adalah reseller ISP ini.
-- Identitas ISP untuk rekap bulanan (singleton, diatur superadmin).
CREATE TABLE IF NOT EXISTS isp_settings (
    id                INT PRIMARY KEY CHECK (id = 1),
    isp_name          TEXT NOT NULL DEFAULT '',
    recap_title       TEXT NOT NULL DEFAULT 'REKAPITULASI PENDAPATAN DAN PEMBAGIAN HASIL RESELLER',
    place             TEXT NOT NULL DEFAULT 'Jakarta',
    bhp_uso_rate      NUMERIC(5,2) NOT NULL DEFAULT 1.75,
    default_isp_share NUMERIC(5,2) NOT NULL DEFAULT 49,
    signer_name       TEXT NOT NULL DEFAULT '',
    signer_title      TEXT NOT NULL DEFAULT 'Finance',
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);
INSERT INTO isp_settings (id) VALUES (1) ON CONFLICT (id) DO NOTHING;
-- % bagian ISP per reseller, dikunci ISP (NULL = pakai default_isp_share).
ALTER TABLE tenants ADD COLUMN IF NOT EXISTS rekap_isp_share NUMERIC(5,2);
-- Logo aplikasi milik ISP (data URL). Kosong = pakai logo Onebit bawaan.
ALTER TABLE isp_settings ADD COLUMN IF NOT EXISTS logo TEXT NOT NULL DEFAULT '';
ALTER TABLE isp_settings ADD COLUMN IF NOT EXISTS logo_dark TEXT NOT NULL DEFAULT '';
