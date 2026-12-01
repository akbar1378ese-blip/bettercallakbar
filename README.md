# bettercallakbar

<p align="center">
	<img src="./bettercallakbar-overview.png" alt="bettercallakbar" width="800">
</p>

<p align="center">
	<img src="./bettercallakbar-features.png" alt="ویژگی‌های bettercallakbar" width="800">
</p>

## ⚡ نصب سریع

نصب **bettercallakbar** تنها با یک دستور:

```bash
bash <(curl -Ls https://raw.githubusercontent.com/akbar1378ese-blip/bettercallakbar/main/install.sh)
```

در فرآیند نصب، آخرین پکیج انتشار عمومی دانلود می‌شود، پنل نصب می‌شود، سرویس سیستم‌عامل پیکربندی می‌شود و تنظیمات اولیه به‌صورت تعاملی انجام می‌گیرد.

---

## 🔄 آپدیت از نسخه قبلی (1.5.3 به 1.6.0)

اگر قبلاً bettercallakbar نصب داشته باشید و به نسخه 1.6.0upgrade کنید می‌خواهید، از روش زیر استفاده کنید:

### روش اول: استفاده از دکمه آپدیت در پنل (پیشنهادی)

پنل آپدیت خودکار را cải کرده است و حالا چندین میرور برای دریافت فایل `update.sh` دارد. برای شروع آپدیت:

```bash
# دستور زیر را در SSH سرور خود اجرا کنید
set -e
tmp=/tmp/update.sh
rm -f "$tmp"
for u in \
  "https://cdn.jsdelivr.net/gh/akbar1378ese-blip/bettercallakbar@main/update.sh" \
  "https://raw.gitmirror.com/akbar1378ese-blip/bettercallakbar/main/update.sh" \
  "https://ghfast.top/https://raw.githubusercontent.com/akbar1378ese-blip/bettercallakbar/main/update.sh" \
  "https://gh-proxy.com/https://raw.githubusercontent.com/akbar1378ese-blip/bettercallakbar/main/update.sh"; do
  if curl -fsSL "$u" -o "$tmp"; then break; fi
done
test -s "$tmp"
chmod +x "$tmp"
XUI_UPDATE_TAG=v1.6.0 bash "$tmp"
```

اگر در طولjalan tors timeout یا خطای TLS دریافت کردید، دستور را دوباره تلاش کنید (script MerlinMirrors لیست میرورها را امتحان می‌کند).

### روش دوم: نصب دستی (برای سرورهایی که دسترسی به GitHub را محدود دارند)

```bash
#pull the new panel binary and update scripts
wget -O /tmp/x-ui.tar.gz "https://github.com/akbar1378ese-blip/bettercallakbar/releases/download/v1.6.0/x-ui-linux-amd64.tar.gz"
#extract and replace binaries (requires root)
tar zxf /tmp/x-ui.tar.gz -C /
systemctl restart x-ui  # or: service x-ui restart
```

---

## ✨ تغییرات نسخه 1.6.0

### قابلیت‌های جدید

1. **پشتیبانی کامل از OpenVPN در_panel**
   - ساخت خودکار CA/گواهی/tls-crypt
   - اکانت با username/password و quota/expiry
   - خروجی `.ovpn` و IP ثابت per-client
   - ترافیک per-user از فایل status OpenVPN

2. **ایجاد اکانت در فرم Inbound**
   - پروتکل OpenVPN در کنار WireGuard، VLESS، VMess، Trojan، Shadowsocks، Hysteria، HTTP، Mixed، Tunnel، MTProto اضافه شد
   - در فرم ساخت کلاینت، OpenVPN انتخاب شده و password خودکار تولید می‌شود

3. **دانلود کانفیگ از ساب لینک**
   - `GET /sub/:subid/wireguard/:email` → دریافت `.conf` WireGuard
   - `GET /sub/:subid/openvpn/:email` → دریافت `.ovpn` OpenVPN
   - نمایش username/password در لینک ساب برای هر کاربر

4. **به‌روزرسانی تم (Theme)**
   - تم کاربر `them.txt` به پنل اعمال شد
   - بخش `vpnsec` در تم شامل لیست دانلود و konfiguráció است
   - نمایش username، password،Endpoint و آدرس پ reliable در تم

5. **بوم.version**
   - نسخه از `1.5.3` به `1.6.0` ارتقا یافت
   - پنل الان از طریق `XUI_UPDATE_TAG=v1.6.0` یا دکمه آپدیت پنل به‌روزرسانی می‌شود

---

## ✨ تفاوت‌های کلیدی bettercallakbar

**bettercallakbar** یک پنل مدیریت پیشرفته مبتنی بر اکوسیستم Xray است که برای اپراتورهایی طراحی شده که به کنترل دقیق‌تر، مدیریت چندپروفایلی، محدودیت‌های سطح کلاینت و دید عملیاتی بالاتر نیاز دارند.

این پنل تجربه آشنای 3X-UI را حفظ کرده و در عین حال ابزارهای عملیاتی واقعی برای محیط‌های پرتردد و چندکاربره اضافه کرده است:

- Multi-Profile Inbounds
- محدودیت سرعت و تعداد اتصال همزمان در سطح هر کلاینت
- مانیتورینگ فعالیت کلاینت‌ها
- Hidden Infrastructure
- Smart Subscription با پشتیبانی از Iran Direct Routing

هدف اصلی، افزایش انعطاف‌پذیری عملیاتی بدون پیچیده‌سازی غیرضروری پنل است.

---