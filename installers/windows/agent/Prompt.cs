using System;
using System.Diagnostics;
using System.Drawing;
using System.Globalization;
using System.Windows.Forms;

// Bu süreç yalnızca seçim döndürür; makine işlemleri yapmaz.
internal static class Prompt {
    [STAThread]
    static int Main(string[] args) {
        int seconds, left, minutes;
        bool force;
        if (args.Length != 6 || !int.TryParse(args[1], out seconds) || !int.TryParse(args[2], out left) ||
            !int.TryParse(args[3], out minutes) || !bool.TryParse(args[4], out force)) return 1;
        bool restart = args[0] == "restart", notice = args[0] == "notice";
        if (!restart && !notice && args[0] != "deploy_package") return 1;
        bool tr = CultureInfo.CurrentUICulture.TwoLetterISOLanguageName == "tr";
        Application.EnableVisualStyles();
        var red = ColorTranslator.FromHtml("BER_PRIMARY");
        var form = new Form { Text = "BerOps", ClientSize = new Size(540,365), BackColor = SystemColors.Window,
            ForeColor = SystemColors.WindowText, Font = new Font("Segoe UI",10), StartPosition = FormStartPosition.CenterScreen,
            FormBorderStyle = FormBorderStyle.FixedDialog, MinimizeBox = false, MaximizeBox = false, TopMost = true,
            Icon = Icon.ExtractAssociatedIcon(Application.ExecutablePath), ControlBox = !force && (notice || restart) };
        form.Controls.Add(new Label { Text = "  B    BerOps", BackColor = red, ForeColor = Color.White,
            Font = new Font("Segoe UI",14,FontStyle.Bold), TextAlign = ContentAlignment.MiddleLeft, Bounds = new Rectangle(0,0,540,50) });
        string title = notice ? (tr ? "Bilgilendirme" : "Information") : restart ? (tr ? "Bilgisayarı yeniden başlat" : "Restart computer") : (tr ? "Paket kurulumu" : "Package installation");
        form.Controls.Add(new Label { Text = title, Font = new Font("Segoe UI",15,FontStyle.Bold), Bounds = new Rectangle(22,62,490,38) });
        form.Controls.Add(new TextBox { Multiline = true, ReadOnly = true, BackColor = form.BackColor, BorderStyle = BorderStyle.None,
            ScrollBars = ScrollBars.Vertical, Text = args[5], Bounds = new Rectangle(24,105,490,110) });
        if (restart) form.Controls.Add(new Label { ForeColor = SystemColors.GrayText, Bounds = new Rectangle(22,270,496,24),
            Text = tr ? "Onaydan 60 saniye sonra uygulamalar kapatılır." : "Apps close 60 seconds after confirmation." });
        var clock = new Label { Bounds = new Rectangle(22,224,496,44), ForeColor = red };
        form.Controls.Add(clock);
        int result = 1;
        var now = new Button { Text = notice ? (tr ? "Anladım" : "Got it") : restart ? (tr ? "Şimdi yeniden başlat" : "Restart now") : (tr ? "Şimdi başlat" : "Start now"),
            BackColor = red, ForeColor = Color.White, FlatStyle = FlatStyle.Flat, Bounds = new Rectangle(310,299,206,42) };
        now.Click += delegate { result = 10; form.Close(); };
        form.Controls.Add(now);
        if (!notice && left > 0) {
            if (!restart) form.Controls.Add(new Label { ForeColor = SystemColors.GrayText, Bounds = new Rectangle(22,270,496,24),
                Text = string.Format(tr ? "Ertelerseniz {0} dakika sonra yeniden sorulur." : "If you defer, you will be asked again in {0} minutes.",minutes) });
            string deferText = restart ? (tr ? "{0} dk ertele ({1} hak)" : "Defer {0} min ({1} left)") : (tr ? "Ertele ({1} hak)" : "Defer ({1} left)");
            var defer = new Button { Text = string.Format(deferText,minutes,left), Bounds = new Rectangle(22,299,260,42) };
            defer.Click += delegate { result = 11; form.Close(); };
            form.Controls.Add(defer);
        }
        // Alt+F4 kurulumu veya zorunlu yeniden başlatmayı iptal edemez; oturum kapanışı engellenmez.
        bool mandatory = !notice && (!restart || force);
        form.FormClosing += delegate(object sender, FormClosingEventArgs e) {
            if (mandatory && result == 1 && e.CloseReason != CloseReason.WindowsShutDown) e.Cancel = true;
        };
        var watch = new Stopwatch();
        var timer = new Timer { Interval = 200 };
        timer.Tick += delegate {
            int n = seconds - (int)watch.Elapsed.TotalSeconds;
            if (n <= 0) { timer.Stop(); result = 12; form.Close(); return; }
            clock.Text = (restart ? force ? (tr ? "Çalışmanızı kaydedin. Süre sonunda zorunlu yeniden başlatma" : "Save your work. Forced restart in") : (tr ? "Yalnızca onaylarsanız yeniden başlatılır. Kalan süre" : "Restart only with confirmation. Time left") : (tr ? "Kurulum otomatik başlayacak" : "Installation starts automatically in")) + string.Format(": {0:00}:{1:00}",n/60,n%60);
        };
        form.Shown += delegate { if (!notice) { watch.Start(); timer.Start(); } };
        Application.Run(form);
        return result;
    }
}
