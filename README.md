# bettercallakbar

<p align="center">
  <img src="./bettercallakbar-overview.png" alt="bettercallakbar overview" width="800">
</p>

<p align="center">
  <img src="./bettercallakbar-features.png" alt="bettercallakbar features" width="800">
</p>

<p align="center">
  پنل مدیریت و توزیع کانفیگ بر پایه Xray با تمرکز روی عملیات واقعی، کنترل دسترسی، و تجربه کاربری بهتر برای مدیر و کاربر.
</p>

---

## bettercallakbar چیست؟

**bettercallakbar** یک پنل وب برای مدیریت اینباندها، کلاینت‌ها، سابسکریپشن‌ها و نودهاست. این پروژه برای استفاده روزمره و عملیاتی ساخته شده: مدیریت سریع، مشاهده وضعیت سرویس، کنترل منابع، و ابزارهایی که برای اداره سرورهای واقعی لازم هستند.

## امکانات اصلی

- **مدیریت اینباند و کلاینت**
  - ساخت و مدیریت اینباندهای Xray
  - مدیریت کلاینت، انقضا، حجم، وضعیت فعال/غیرفعال و لینک اتصال
  - پشتیبانی از پروتکل‌های رایج مانند VLESS، VMess، Trojan، Shadowsocks، WireGuard، MTProto و OpenVPN

- **داشبورد عملیاتی**
  - نمایش وضعیت Xray، مصرف CPU/RAM، ترافیک، تعداد اتصال‌ها و اطلاعات سیستم
  - کارت امنیت برای شناسایی IPهای مشکوک با امکان بلاک دستی/خودکار در فایروال سرور
  - امکان روشن/خاموش کردن مانیتور امنیت برای کاهش فشار روی سیستم وقتی لازم نیست
  - کنترل سریع سرویس‌ها شامل توقف/ری‌استارت Xray و دکمه‌های استارت/ری‌استارت همه کرها (Xray + MTProto + OpenVPN)

- **سابسکریپشن و تحویل کانفیگ**
  - لینک سابسکریپشن JSON و سازگار با کلاینت‌ها
  - صفحه سابسکریپشن با رابط کاربری واکنش‌گرا
  - QR Code و ابزارهای کپی سریع

- **چندنودی و مدیریت مرکزی**
  - اتصال و مدیریت نودها
  - همگام‌سازی تنظیمات و مانیتورینگ وضعیت

- **ابزارهای مدیریتی**
  - بکاپ/ریستور دیتابیس
  - مدیریت لاگ‌ها
  - تنظیمات امنیتی پنل، Telegram Bot و گزینه‌های پیشرفته Xray

## نصب سریع

برای نصب روی سرور لینوکس (Ubuntu/Debian) دستور زیر را اجرا کنید:

```bash
bash <(curl -Ls https://raw.githubusercontent.com/akbar1378ese-blip/bettercallakbar/main/install.sh)
```

نصب‌کننده آخرین ریلیز منتشرشده را دانلود می‌کند، سرویس را تنظیم می‌کند و مراحل اولیه را انجام می‌دهد.

## آپدیت

برای آپدیت می‌توانید دوباره همان اسکریپت نصب را اجرا کنید یا از گزینه آپدیت داخل پنل استفاده کنید:

```bash
bash <(curl -Ls https://raw.githubusercontent.com/akbar1378ese-blip/bettercallakbar/main/install.sh)
```

## دسترسی و مسیرهای مهم

- پنل وب: `http://SERVER_IP:PORT/panel/`
- سابسکریپشن: `http://SERVER_IP:PORT/sub/`
- سرویس systemd: `x-ui`
- فایل تنظیمات/دیتابیس (نصب استاندارد لینوکس): `/etc/x-ui/`

## دستورات کاربردی

```bash
x-ui
x-ui start
x-ui stop
x-ui restart
x-ui status
x-ui log
```

## Build from source

پیش‌نیازها:
- Go 1.25+
- Node.js 20+
- ابزارهای CGO برای build کامل SQLite

```bash
git clone https://github.com/akbar1378ese-blip/bettercallakbar.git
cd bettercallakbar
cd frontend && npm ci && npm run build && cd ..
go build -o x-ui .
```

برای توسعه فرانت‌اند:

```bash
cd frontend
npm run dev
```

## نکات امنیتی

- پس از نصب، رمز عبور ادمین، مسیر پنل و پورت را تغییر دهید.
- در صورت امکان پنل را پشت HTTPS/Reverse Proxy قرار دهید.
- مانیتور امنیت پنل می‌تواند IPهای پرخطر را شناسایی کند؛ بلاک خودکار را با آگاهی و بر اساس نیاز فعال کنید.

## حمایت مالی

اگر این پروژه برای شما مفید بوده و مایلید از توسعه آن حمایت کنید:

- [حمایت مالی از bettercallakbar](https://reymit.ir/bettercallakbar)

## License

This project is distributed under the license included in the repository.
