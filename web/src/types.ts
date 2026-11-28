export interface Admin {
  id: string
  username: string
  oidc_sub: string | null
  must_change_password: boolean
}

export interface Network {
  id: string
  display_name: string
  network_name: string
  peer_urls: string[]
  admin_ssh: string
  admin_cli: string
  group_name: string
  cidr: string
  pool_start: string
  pool_end: string
  ready_addr: string
  enabled: boolean
  created_at: number
  updated_at: number
}

export interface Device {
  id: string
  user_id: string
  username: string
  email: string
  platform: string
  name: string
  status: string
  network_id: string | null
  ipv4: string | null
  credential_id: string | null
  credential_expires_at: number | null
  last_seen_at: number | null
  created_at: number
}

export interface User {
  id: string
  username: string
  email: string
  status: string
  last_login_at?: number | null
}

export interface Audit {
  ID: number
  CreatedAt: number
  ActorType: string
  ActorID: string
  Action: string
  TargetType: string
  TargetID: string
  NetworkID: string | null
  Result: string
  DetailJSON: string
  RequestID: string
}

export interface Overview {
  users: number
  networks: number
  devices: number
  online: number
  expiring_credentials: number
}

export interface NetworkPayload {
  display_name: string
  network_name: string
  peer_urls: string[]
  admin_ssh: string
  admin_cli: string
  group_name: string
  cidr: string
  pool_start: string
  pool_end: string
  ready_addr: string
  enabled: boolean
}
