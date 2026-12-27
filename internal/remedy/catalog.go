package remedy

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strings"

	"sismo/internal/analysis"
)

type Effect string

const (
	EffectNone    Effect = "none"
	EffectBlink   Effect = "blink"
	EffectRestart Effect = "restart"
)

type Remedy struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	What     string `json:"what"`
	When     string `json:"when"`
	Caution  string `json:"caution"`
	Effect   Effect `json:"effect"`
	Admin    bool   `json:"admin"`
	Undoable bool   `json:"undoable"`
	apply    func(Context) (string, error)
	undo     func(Context, string) (string, error)
}

type Context struct {
	InterfaceIndex int
	PID            uint32
	Process        string
}

var (
	ErrUnknown       = errors.New("correção desconhecida")
	ErrNotUndoable   = errors.New("esta correção não pode ser desfeita")
	ErrNoAdapter     = errors.New("nenhuma placa de rede ativa foi encontrada")
	ErrNeedsAdmin    = errors.New("esta correção precisa que o Sismo seja aberto como administrador")
	ErrInvalidTarget = errors.New("programa inválido")
)

const (
	prelude       = "$ErrorActionPreference = 'Stop'; $ProgressPreference = 'SilentlyContinue'; [Console]::OutputEncoding = [Text.UTF8Encoding]::new($false); "
	deliveryKey   = `HKLM:\SOFTWARE\Policies\Microsoft\Windows\DeliveryOptimization`
	wifiPowerIDs  = "19cbb8fa-5279-450e-9fac-8a3d5fedd0c1 12bbebe6-58d6-4636-95bb-3217ef867c1a"
	noUndo        = "{}"
	backgroundPct = 20
)

func constant(script string) func(Context) (string, error) {
	return func(Context) (string, error) { return script, nil }
}

func onAdapter(format string) func(Context) (string, error) {
	return func(c Context) (string, error) {
		if c.InterfaceIndex <= 0 {
			return "", ErrNoAdapter
		}
		return fmt.Sprintf(format, c.InterfaceIndex), nil
	}
}

var catalog = []Remedy{
	{
		ID: analysis.RemedyFlushDNS, Title: "Limpar endereços guardados", Effect: EffectNone,
		What:  "Apaga a lista de endereços de sites que o Windows guardou. Ele monta outra sozinho.",
		When:  "Um site não abre, mas os outros funcionam.",
		apply: constant("Clear-DnsClientCache"),
	},
	{
		ID: analysis.RemedyFastDNS, Title: "Usar um DNS mais confiável", Effect: EffectNone, Admin: true, Undoable: true,
		What:    "Troca o serviço que encontra os sites pelos da Cloudflare e do Google.",
		When:    "Os sites demoram para começar a abrir ou o erro fala em DNS.",
		Caution: "Em rede de empresa ou escola, sistemas internos podem parar de abrir.",
		apply: onAdapter(`$i = %[1]d; $key = (Get-NetAdapter -InterfaceIndex $i).InterfaceGuid; ` +
			`$old = @('Tcpip','Tcpip6' | ForEach-Object { (Get-ItemProperty "HKLM:\SYSTEM\CurrentControlSet\Services\$_\Parameters\Interfaces\$key" -ErrorAction SilentlyContinue).NameServer -split '[, ]' } | Where-Object { $_ }); ` +
			`$new = @('1.1.1.1','8.8.8.8'); ` +
			`$six = @((Get-DnsClientServerAddress -InterfaceIndex $i -AddressFamily IPv6).ServerAddresses | Where-Object { $_ -notlike 'fec0*' }); ` +
			`if ($six.Count -gt 0) { $new += '2606:4700:4700::1111','2001:4860:4860::8888' }; ` +
			`Set-DnsClientServerAddress -InterfaceIndex $i -ServerAddresses $new; Clear-DnsClientCache; ` +
			`@{ index = $i; servers = $old } | ConvertTo-Json -Compress`),
		undo: undoDNS,
	},
	{
		ID: analysis.RemedyRenewIP, Title: "Pedir um novo endereço ao roteador", Effect: EffectBlink, Admin: true,
		What: "Renova o endereço do computador na rede da casa.",
		When: "O computador conecta no Wi-Fi ou no cabo, mas fica sem internet.",
		apply: onAdapter(`$c = Get-CimInstance Win32_NetworkAdapterConfiguration -Filter 'InterfaceIndex=%d'; ` +
			`if (-not $c.DHCPEnabled) { throw 'Esta placa usa um endereço fixo e não precisa de renovação.' }; ` +
			`$r = $c | Invoke-CimMethod -MethodName RenewDHCPLease; if ($r.ReturnValue -notin 0,1) { throw "O roteador não renovou o endereço (código $($r.ReturnValue))." }; Clear-DnsClientCache`),
	},
	{
		ID: analysis.RemedyAdapter, Title: "Reiniciar a placa de rede", Effect: EffectBlink, Admin: true,
		What:  "Desliga e liga a placa de rede do computador.",
		When:  "A conexão ficou instável sem motivo aparente.",
		apply: onAdapter(`Get-NetAdapter -InterfaceIndex %d | Restart-NetAdapter -Confirm:$false`),
	},
	{
		ID: analysis.RemedyWiFiPower, Title: "Manter o Wi-Fi em potência máxima", Effect: EffectNone, Admin: true, Undoable: true,
		What:    "Impede que o Windows reduza a potência do Wi-Fi para economizar energia.",
		When:    "O Wi-Fi oscila mesmo perto do roteador.",
		Caution: "Em notebooks, a bateria dura um pouco menos.",
		apply: constant(`$text = powercfg /query SCHEME_CURRENT ` + wifiPowerIDs + ` | Out-String; ` +
			`$v = @([regex]::Matches($text, '0x[0-9a-fA-F]{8}') | Select-Object -Last 2 | ForEach-Object { [Convert]::ToInt32($_.Value, 16) }); ` +
			`if ($v.Count -ne 2) { throw 'Este computador não oferece esse ajuste.' }; ` +
			`powercfg /setacvalueindex SCHEME_CURRENT ` + wifiPowerIDs + ` 0; powercfg /setdcvalueindex SCHEME_CURRENT ` + wifiPowerIDs + ` 0; powercfg /setactive SCHEME_CURRENT; ` +
			`if ($LASTEXITCODE -ne 0) { throw 'O Windows não aceitou a mudança.' }; @{ ac = $v[0]; dc = $v[1] } | ConvertTo-Json -Compress`),
		undo: undoWiFiPower,
	},
	{
		ID: analysis.RemedyUpdates, Title: "Limitar atualizações em segundo plano", Effect: EffectNone, Admin: true, Undoable: true,
		What:    fmt.Sprintf("As atualizações do Windows passam a usar no máximo %d%% da velocidade e deixam de ser enviadas para outros computadores.", backgroundPct),
		When:    "A internet fica lenta quando o Windows baixa atualizações.",
		Caution: "As atualizações continuam chegando, só que mais devagar. O Windows passa a mostrar que esse ajuste é gerenciado.",
		apply: constant(`$k = '` + deliveryKey + `'; $new = -not (Test-Path $k); if ($new) { New-Item $k -Force | Out-Null }; ` +
			`$p = Get-ItemProperty $k; $old = @{ created = $new; mode = $p.DODownloadMode; limit = $p.DOPercentageMaxBackgroundBandwidth }; ` +
			fmt.Sprintf(`Set-ItemProperty $k DODownloadMode 0 -Type DWord; Set-ItemProperty $k DOPercentageMaxBackgroundBandwidth %d -Type DWord; `, backgroundPct) +
			`Restart-Service DoSvc -Force -ErrorAction SilentlyContinue; $old | ConvertTo-Json -Compress`),
		undo: undoUpdates,
	},
	{
		ID: analysis.RemedyAutotuning, Title: "Restaurar o ajuste automático de velocidade", Effect: EffectNone, Admin: true,
		What:  "Devolve ao Windows o controle do tamanho dos blocos que ele recebe.",
		When:  "O download fica muito abaixo do plano mesmo com cabo.",
		apply: constant(`netsh interface tcp set global autotuninglevel=normal | Out-Null; if ($LASTEXITCODE -ne 0) { throw 'O Windows não aceitou a mudança.' }`),
	},
	{
		ID: analysis.RemedyReset, Title: "Redefinir a rede do Windows", Effect: EffectRestart, Admin: true,
		What:    "Volta as configurações de rede do Windows ao padrão de fábrica.",
		When:    "Nada mais resolveu.",
		Caution: "Apaga endereços fixos configurados à mão e pode afetar VPNs. Só termina depois de reiniciar o computador.",
		apply:   constant(`netsh winsock reset | Out-Null; if ($LASTEXITCODE -ne 0) { throw 'O Windows não aceitou a redefinição.' }; netsh int ip reset | Out-Null; Clear-DnsClientCache`),
	},
	{
		ID: analysis.RemedyCloseApp, Title: "Fechar um programa", Effect: EffectNone,
		What:    "Pede para o programa fechar, como se você clicasse no X.",
		When:    "Um programa está usando a conexão e você não precisa dele agora.",
		Caution: "Se houver algo não salvo, o próprio programa avisa antes de fechar.",
		apply: func(c Context) (string, error) {
			if c.PID <= 4 || !validProcess(c.Process) {
				return "", ErrInvalidTarget
			}
			return fmt.Sprintf(`$name = '%s'; $p = Get-Process -Id %d; if ($p.ProcessName -ne $name) { throw 'O programa já foi fechado.' }; `+
				`$open = @(Get-Process -Name $name | Where-Object { $_.MainWindowHandle -ne 0 }); if ($open.Count -eq 0) { throw 'O programa roda em segundo plano. Feche pelo ícone ao lado do relógio.' }; `+
				`$open | ForEach-Object { [void]$_.CloseMainWindow() }`, c.Process, c.PID), nil
		},
	},
}

func validProcess(name string) bool {
	if name == "" || len(name) > 120 {
		return false
	}
	return !strings.ContainsFunc(name, func(r rune) bool {
		return r < ' ' || strings.ContainsRune("'\"`$;|&<>(){}[]*?\\/:‘’‚‛", r)
	})
}

func undoDNS(_ Context, data string) (string, error) {
	var saved struct {
		Index   int      `json:"index"`
		Servers []string `json:"servers"`
	}
	if err := json.Unmarshal([]byte(data), &saved); err != nil {
		return "", err
	}
	if saved.Index <= 0 {
		return "", ErrNoAdapter
	}
	reset := fmt.Sprintf(`Set-DnsClientServerAddress -InterfaceIndex %d -ResetServerAddresses; `, saved.Index)
	if len(saved.Servers) == 0 {
		return reset + `Clear-DnsClientCache`, nil
	}
	quoted := make([]string, len(saved.Servers))
	for i, s := range saved.Servers {
		address, err := netip.ParseAddr(s)
		if err != nil || address.Zone() != "" {
			return "", fmt.Errorf("DNS guardado inválido: %q", s)
		}
		quoted[i] = "'" + address.String() + "'"
	}
	return reset + fmt.Sprintf(`Set-DnsClientServerAddress -InterfaceIndex %d -ServerAddresses @(%s); Clear-DnsClientCache`, saved.Index, strings.Join(quoted, ",")), nil
}

func undoWiFiPower(_ Context, data string) (string, error) {
	var saved struct {
		AC uint8 `json:"ac"`
		DC uint8 `json:"dc"`
	}
	if err := json.Unmarshal([]byte(data), &saved); err != nil {
		return "", err
	}
	return fmt.Sprintf(`powercfg /setacvalueindex SCHEME_CURRENT %[1]s %[2]d; powercfg /setdcvalueindex SCHEME_CURRENT %[1]s %[3]d; powercfg /setactive SCHEME_CURRENT`, wifiPowerIDs, saved.AC, saved.DC), nil
}

func undoUpdates(_ Context, data string) (string, error) {
	var saved struct {
		Created bool `json:"created"`
		Mode    *int `json:"mode"`
		Limit   *int `json:"limit"`
	}
	if err := json.Unmarshal([]byte(data), &saved); err != nil {
		return "", err
	}
	restore := func(name string, value *int) string {
		if value == nil {
			return fmt.Sprintf(`Remove-ItemProperty $k %s -ErrorAction SilentlyContinue; `, name)
		}
		return fmt.Sprintf(`Set-ItemProperty $k %s %d -Type DWord; `, name, *value)
	}
	script := `$k = '` + deliveryKey + `'; if (Test-Path $k) { ` + restore("DODownloadMode", saved.Mode) + restore("DOPercentageMaxBackgroundBandwidth", saved.Limit)
	if saved.Created {
		script += `if (-not (Get-Item $k).Property) { Remove-Item $k }; `
	}
	return script + `}; Restart-Service DoSvc -Force -ErrorAction SilentlyContinue`, nil
}

func Catalog() []Remedy { return slices.Clone(catalog) }

func Find(id string) (Remedy, error) {
	i := slices.IndexFunc(catalog, func(r Remedy) bool { return r.ID == id })
	if i < 0 {
		return Remedy{}, ErrUnknown
	}
	return catalog[i], nil
}
