package build

import "github.com/BerkayAtag/BerOps/server/internal/catalog"

// featured, konsolda önce gösterilen, kurumlarda en sık kullanılan uygulamalardır.
var featured = map[string]bool{}

func init() {
	for _, id := range []string{
		"Google.Chrome", "Mozilla.Firefox", "Mozilla.Firefox.ESR", "Mozilla.Firefox.tr", "Microsoft.Edge", "Adobe.Acrobat.Reader.64-bit", "Adobe.Acrobat.Reader.32-bit",
		"7zip.7zip", "Notepad++.Notepad++", "VideoLAN.VLC", "RARLab.WinRAR", "Zoom.Zoom", "Microsoft.Teams", "Microsoft.VisualStudioCode",
		"Git.Git", "Python.Python.3.13", "Python.Python.3.12", "OpenJS.NodeJS.LTS", "Oracle.JavaRuntimeEnvironment", "EclipseAdoptium.Temurin.21.JRE",
		"EclipseAdoptium.Temurin.17.JRE", "EclipseAdoptium.Temurin.8.JRE", "Microsoft.PowerShell", "PuTTY.PuTTY", "WinSCP.WinSCP",
		"WiresharkFoundation.Wireshark", "TheDocumentFoundation.LibreOffice", "KeePassXCTeam.KeePassXC",
		"DominikReichl.KeePass", "GIMP.GIMP.3", "Inkscape.Inkscape", "IrfanSkiljan.IrfanView", "Foxit.FoxitReader", "TeamViewer.TeamViewer",
		"AnyDesk.AnyDesk", "OpenVPNTechnologies.OpenVPN", "OpenVPNTechnologies.OpenVPNConnect", "WireGuard.WireGuard", "Docker.DockerDesktop",
		"DBeaver.DBeaver.Community", "Microsoft.SQLServerManagementStudio.22", "Microsoft.SQLServerManagementStudio",
		"Microsoft.VCRedist.2015+.x64", "Microsoft.VCRedist.2015+.x86", "Microsoft.DotNet.DesktopRuntime.8", "Microsoft.DotNet.DesktopRuntime.9",
		"Microsoft.DotNet.Runtime.8", "Microsoft.EdgeWebView2Runtime", "Microsoft.PowerToys", "Greenshot.Greenshot",
		"ShareX.ShareX", "OBSProject.OBSStudio", "Audacity.Audacity", "SumatraPDF.SumatraPDF", "Citrix.Workspace", "Omnissa.HorizonClient",
		"Cisco.Webex", "SlackTechnologies.Slack", "Bitwarden.Bitwarden", "AgileBits.1Password", "Amazon.AWSCLI", "Microsoft.AzureCLI",
		"JetBrains.IntelliJIDEA.Community", "JetBrains.PyCharm.Community", "Dell.CommandUpdate",
		"Lenovo.SystemUpdate", "Intel.IntelDriverAndSupportAssistant", "Google.GoogleDrive", "Dropbox.Dropbox", "Microsoft.OneDrive", "geeksoftwareGmbH.PDF24Creator",
	} {
		featured["winget:"+id] = true
	}
	for _, t := range []string{
		"google-chrome", "firefox", "microsoft-edge", "visual-studio-code", "zoom", "slack", "microsoft-teams", "microsoft-office", "adobe-acrobat-reader",
		"vlc", "iterm2", "docker-desktop", "postman", "1password", "bitwarden", "keepassxc", "rectangle", "the-unarchiver", "libreoffice",
		"gimp", "inkscape", "wireshark-app", "teamviewer", "anydesk", "webex", "citrix-workspace", "dropbox", "google-drive", "onedrive", "figma",
		"dbeaver-community", "github", "cyberduck", "obs", "temurin", "openvpn-connect", "microsoft-auto-update", "company-portal", "powershell",
	} {
		featured["cask:"+t] = true
	}
}

// Finish, öne çıkanları işaretler ve elle kurulması gereken türleri belirler.
func Finish(entries []*catalog.Entry) {
	for _, e := range entries {
		e.Featured = featured[e.ID]
	}
}
