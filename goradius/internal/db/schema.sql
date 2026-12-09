CREATE TABLE IF NOT EXISTS pppoe_profiles (
    id BIGSERIAL PRIMARY KEY,
    name TEXT NOT NULL UNIQUE,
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

-- Billing & Isolasi Otomatis additions
ALTER TABLE pppoe_users ADD COLUMN IF NOT EXISTS customer_status TEXT NOT NULL DEFAULT 'Active';
ALTER TABLE pppoe_users ADD COLUMN IF NOT EXISTS billing_due_day INT NOT NULL DEFAULT 1;
ALTER TABLE pppoe_users ADD COLUMN IF NOT EXISTS auto_isolate BOOLEAN NOT NULL DEFAULT true;
ALTER TABLE pppoe_users ADD COLUMN IF NOT EXISTS activated_at TIMESTAMPTZ NOT NULL DEFAULT now();

ALTER TABLE tenants ADD COLUMN IF NOT EXISTS auto_isolir_enabled BOOLEAN NOT NULL DEFAULT true;
ALTER TABLE tenants ADD COLUMN IF NOT EXISTS isolir_grace_days INT NOT NULL DEFAULT 0;
ALTER TABLE pppoe_profiles ADD COLUMN IF NOT EXISTS isolir_profile_id BIGINT REFERENCES pppoe_profiles(id);

CREATE TABLE IF NOT EXISTS hotspot_profiles (
    id BIGSERIAL PRIMARY KEY,
    name TEXT NOT NULL,
    price NUMERIC(10,2) DEFAULT 0,
    rate_limit TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'Active',
    nas_id BIGINT REFERENCES nas(id),
    tenant_id BIGINT REFERENCES tenants(id) NOT NULL,
    validity_seconds INT NOT NULL DEFAULT 86400,
    shared_users INT NOT NULL DEFAULT 1,
    quota_bytes BIGINT DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS hotspot_profiles_tenant_name_uidx ON hotspot_profiles (tenant_id, name);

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
CREATE INDEX IF NOT EXISTS idx_radacct_username ON radacct(username);
CREATE INDEX IF NOT EXISTS idx_radacct_tenant ON radacct(tenant_id);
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
    provider TEXT NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT false,
    is_production BOOLEAN NOT NULL DEFAULT false,
    merchant_code TEXT NOT NULL DEFAULT '',
    api_key TEXT NOT NULL DEFAULT '',
    private_key TEXT NOT NULL DEFAULT '',
    client_key TEXT NOT NULL DEFAULT '',
    fee_borne_by TEXT NOT NULL DEFAULT 'customer',
    callback_token TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX IF NOT EXISTS payment_gateway_configs_tenant_provider_uidx ON payment_gateway_configs (tenant_id, provider);

ALTER TABLE ip_pools ADD COLUMN IF NOT EXISTS nas_id BIGINT REFERENCES nas(id);
ALTER TABLE tenants ADD COLUMN IF NOT EXISTS isolir_pool TEXT;
ALTER TABLE tenants ADD COLUMN IF NOT EXISTS portal_server_ip TEXT;




