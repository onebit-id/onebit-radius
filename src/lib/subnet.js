function ipToInt(octets) {
  return octets[0] * 16777216 + octets[1] * 65536 + octets[2] * 256 + octets[3]
}

function intToIp(n) {
  return [
    Math.floor(n / 16777216) % 256,
    Math.floor(n / 65536) % 256,
    Math.floor(n / 256) % 256,
    n % 256,
  ].join('.')
}

/**
 * Parses a CIDR subnet (e.g. "10.10.5.0/24") and derives the pool layout:
 * the first host address becomes the gateway, the rest of the usable
 * host range (excluding gateway, network, and broadcast) becomes the pool.
 */
export function computePoolFromCidr(input) {
  const match = /^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})\/(\d{1,2})$/.exec((input || '').trim())
  if (!match) {
    throw new Error('Format subnet tidak valid, gunakan contoh: 10.10.5.0/24')
  }

  const octets = match.slice(1, 5).map(Number)
  const prefix = Number(match[5])

  if (octets.some((o) => o < 0 || o > 255)) {
    throw new Error('Format subnet tidak valid, gunakan contoh: 10.10.5.0/24')
  }
  if (prefix < 8 || prefix > 30) {
    throw new Error('Prefix subnet harus antara /8 dan /30')
  }

  const size = 2 ** (32 - prefix)
  const ipInt = ipToInt(octets)
  const networkInt = Math.floor(ipInt / size) * size
  const broadcastInt = networkInt + size - 1
  const gatewayInt = networkInt + 1
  const rangeStartInt = networkInt + 2
  const rangeEndInt = broadcastInt - 1

  if (rangeEndInt < rangeStartInt) {
    throw new Error('Subnet terlalu kecil untuk dialokasikan, gunakan minimal /30')
  }

  return {
    network: intToIp(networkInt),
    gateway: intToIp(gatewayInt),
    rangeStart: intToIp(rangeStartInt),
    rangeEnd: intToIp(rangeEndInt),
    total: rangeEndInt - rangeStartInt + 1,
  }
}

/**
 * Validates that a NAS IP is an exact single router address, not a network
 * or wildcard (e.g. "0.0.0.0/0" or "0.0.0.0"), which would otherwise let a
 * NAS entry match any/every incoming device.
 */
export function validateExactHostIp(input) {
  const value = (input || '').trim()

  if (value.includes('/')) {
    throw new Error('NAS harus berupa IP exact router, bukan network/CIDR (contoh: 192.168.88.1)')
  }

  const match = /^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})$/.exec(value)
  if (!match) {
    throw new Error('Format IP tidak valid, gunakan contoh: 192.168.88.1')
  }

  const octets = match.slice(1, 5).map(Number)
  if (octets.some((o) => o < 0 || o > 255)) {
    throw new Error('Format IP tidak valid, gunakan contoh: 192.168.88.1')
  }
  if (octets.every((o) => o === 0)) {
    throw new Error('IP 0.0.0.0 (wildcard) tidak diperbolehkan, gunakan IP router yang sebenarnya')
  }

  return value
}
