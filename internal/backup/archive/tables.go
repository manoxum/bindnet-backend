// Package archive e o conteudo de uma copia: as tabelas incluidas, a
// exportacao, o restauro e a cifra do ficheiro .bnbk.
package archive

// table e uma tabela incluida na copia. where filtra linhas (vazio = todas).
type table struct {
	name  string
	where string
}

// tables esta na ordem pai -> filho (restauro insere nesta ordem; as 3 FKs
// do schema sao pangolin_account_* -> pangolin_accounts e
// hotspot_vouchers -> hotspot_voucher_batches). Ficam de fora, de
// proposito: trafego, historicos, sessoes, consultas DNS, eventos do
// monitor, consumo por dia e por hora, contagens de consultas e de
// verificacoes, resultados das copias, simulacoes de rede, peers descobertos,
// ligacoes IP->plano (republicadas a cada 15 s) e ficheiros partilhados
// (os metadados nao servem sem os ficheiros em disco). backup_config tambem
// fica de fora: restaurar nao mexe nos destinos nem na frase-passe atuais.
// trace_copies e trace_copy_config: a copia temporaria nao sobrevive a um restauro.
// admin_second_step_* tambem: restaurar noutro computador deixava o dono de fora.
var tables = []table{
	{name: "ca"},
	{name: "certificates"},
	{name: "local_dns_tlds"},
	{name: "local_dns_records"},
	{name: "discover_routes"},
	{name: "discover_node_identity"},
	{name: "discover_configured_peers"},
	{name: "panel_config"},
	{name: "dns_config"},
	{name: "hotspot_config"},
	// A senha fica sem abrir até reconfigurar o router nesta máquina: a
	// chave que a cifra (DATA_DIR/router.key) não entra na cópia, mesmo
	// procedimento do segredo do código temporário (ver internal/routerconn).
	{name: "router_credentials"},
	{name: "hotspot_blocked_devices"},
	{name: "hotspot_device_info"},
	{name: "hotspot_global_limits"},
	{name: "hotspot_device_limits"},
	{name: "hotspot_device_credit"},
	{name: "hotspot_device_time"},
	{name: "hotspot_profiles"},
	{name: "hotspot_content_plans"},
	{name: "hotspot_content_rules"},
	{name: "hotspot_content_categories"},
	// Dominios de categorias sincronizadas por URL voltam pelo sync; so
	// as categorias manuais/semeadas precisam dos dominios na copia.
	{name: "hotspot_content_category_domains", where: "category_slug IN (SELECT slug FROM hotspot_content_categories WHERE source_urls = '')"},
	{name: "hotspot_content_schedules"},
	{name: "hotspot_comm_rules"},
	{name: "hotspot_voucher_batches"},
	{name: "hotspot_vouchers"},
	{name: "hotspot_device_subscriptions"}, // sem ela o perfil comprado ficava para sempre
	{name: "hotspot_messages"},
	{name: "pangolin_config"},
	{name: "pangolin_sites"},
	{name: "pangolin_resources"},
	{name: "pangolin_accounts"},
	{name: "pangolin_account_sites"},
	{name: "pangolin_account_resources"},
	{name: "integration_tokens"},
	{name: "integration_sites"},
	{name: "mesh_exposures"},
	{name: "mesh_tunnels"},
	{name: "mesh_gateway"},
	{name: "mesh_pairings"},
	{name: "mesh_mobile_vpn"}, // refere mesh_pairings: tem de ser limpa com ela
	{name: "mesh_mobile_hotspot"},
	{name: "mesh_mobile_find_by_id"},
	{name: "mesh_permissions"},
	// O SSH da malha tambem refere mesh_pairings. As chaves vao juntas: sem as do
	// gateway, os outros nos viam uma chave nova e recusavam o terminal.
	{name: "mesh_ssh_gateway"},
	{name: "mesh_ssh_peers"},
	{name: "mesh_ssh_host_keys"},
	{name: "mesh_ssh_requests", where: "false"}, // historico: so se limpa
	{name: "mesh_remote_control"},
	{name: "mesh_access_password"}, // antes de mesh_remote_password, que a refere
	{name: "mesh_remote_password"},
	{name: "mesh_remote_user_node"},
	{name: "mesh_remote_attempts"},
	{name: "mesh_remote_user_entry", where: "FALSE"}, // quem abriu as sessoes de agora
	{name: "mesh_external_display"},
	// Todas as que referem mesh_pairings tem de estar aqui: o TRUNCATE falha se
	// faltar uma, e nada se restaura. As passageiras vao sem linhas.
	{name: "mesh_session_media"},
	{name: "mesh_session_policy"}, // refere mesh_pairings: sem ela nada se restaurava
	{name: "mesh_relay_offers"},
	{name: "mesh_relay_peers", where: "FALSE"},
	// Uma copia antiga traria de volta uma pasta ja revogada: volta-se a oferecer.
	{name: "mesh_folders", where: "FALSE"},
	// A camara e o micro autorizam-se outra vez no celular: uma copia antiga nao pode repor o que ele revogou.
	{name: "mesh_phone_devices", where: "FALSE"},
	{name: "phone_mesh_visibility"},
	{name: "app_integrations"},
	{name: "vpn_settings"},
	{name: "hotspot_device_vpn"},
	{name: "vpn_dynamic_profiles"},
	{name: "snx_settings"},
	{name: "snx_access"},
	{name: "dns_global_filter"},
	{name: "dns_query_log_config"},
	{name: "notify_config"},
	{name: "monitor_targets"},
}

// postRestore corre no fim do restauro, na mesma transacao: as categorias
// sincronizadas ficam sem dominios ate ao proximo sync, que se forca aqui.
var postRestore = []string{
	`UPDATE hotspot_content_categories SET last_synced_at = NULL WHERE source_urls <> ''`,
	// Uma copia feita antes de as partilhas ficarem de fora ainda as traz.
	`DELETE FROM mesh_folders`,
}
