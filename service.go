package main

import (
	"net"
	"strings"
	"sync"

	"golang.org/x/net/publicsuffix"
)

// Service + role attribution for NAMED targets ("who is the client talking to,
// and what kind of endpoint is it"). This layer is READ-TIME ONLY: nothing here
// is stored in the rollup, whose category is frozen inside the bbolt key, so a
// rule change re-labels all retained history the moment the panel restarts.
//
// Two axes, deliberately distinct from `category` (which mixes "whose backbone"
// with "which brand"):
//
//   - service: WHO — a human label ("AppLovin", "Picsart") or, by default, the
//     registrable domain (eTLD+1, "picsart.com"), so an unknown host names
//     itself instead of drowning in "other";
//   - role: WHAT KIND — ads, telemetry, push, cdn, media, sync, proxy, dns.
//     A role is assigned only where the hostname is unambiguous
//     (ms.applovin.com is only ever the AppLovin SDK) and never asserts human
//     intent; the verdict engine may cite it as a reason, never as proof.
//
// Rules are a suffix table (the rule for "applovin.com" matches the apex and
// every label beneath it; the longest suffix wins), extended per deployment
// from clients.yaml `services:` — the same pattern as `target_names`.

const (
	roleAds       = "ads"       // ad-network SDK / ad serving
	roleTelemetry = "telemetry" // analytics, crash reporting, attribution SDKs
	rolePush      = "push"      // push-notification transports
	roleCDN       = "cdn"       // static-asset edges of a known brand
	roleMedia     = "media"     // audio/video streaming payload hosts
	roleSync      = "sync"      // cloud backup / photo / drive sync
	roleProxy     = "proxy"     // relays and tunnels (Private Relay, WARP)
	roleDNS       = "dns"       // encrypted-DNS resolvers
	roleUpdate    = "update"    // operating system software updates
	roleSystem    = "system"    // certificate validation and similar OS services
)

// serviceRule describes one hostname suffix. Category, when set, is the coarse
// rollup category categorize() assigns at capture time (e.g. "ads") so the Mix,
// the board and the verdict engine see the role without per-target rows.
type serviceRule struct {
	Service  string `yaml:"service"`
	Role     string `yaml:"role"`
	Category string `yaml:"category"`
}

// SDK traffic can run in the background without any interaction.
func isSDKRole(role string) bool {
	return role == roleAds || role == roleTelemetry
}

// isLeaderRole reports whether a service with this role can headline an
// activity session. Infrastructure roles never lead: "the person used
// Cloudflare" is not an answer to "what were they doing".
func isLeaderRole(role string) bool {
	switch role {
	case roleAds, roleTelemetry, rolePush, roleCDN, roleSync, roleProxy, roleDNS, roleUpdate, roleSystem:
		return false
	}
	return true
}

// builtinServiceRules — keyed by domain suffix. Keep entries unambiguous: a
// suffix that serves both a consumer product and an SDK (graph.facebook.com,
// googleapis.com) gets no role here; be specific instead (the SDK subdomain).
var builtinServiceRules = map[string]serviceRule{
	// Ad networks / mediation.
	"applovin.com":          {Service: "AppLovin", Role: roleAds, Category: "ads"},
	"vungle.com":            {Service: "Vungle", Role: roleAds, Category: "ads"},
	"unityads.unity3d.com":  {Service: "Unity Ads", Role: roleAds, Category: "ads"},
	"ironsrc.com":           {Service: "ironSource", Role: roleAds, Category: "ads"},
	"chartboost.com":        {Service: "Chartboost", Role: roleAds, Category: "ads"},
	"inmobi.com":            {Service: "InMobi", Role: roleAds, Category: "ads"},
	"mintegral.com":         {Service: "Mintegral", Role: roleAds, Category: "ads"},
	"pangle.io":             {Service: "Pangle", Role: roleAds, Category: "ads"},
	"adcolony.com":          {Service: "AdColony", Role: roleAds, Category: "ads"},
	"moloco.com":            {Service: "Moloco", Role: roleAds, Category: "ads"},
	"liftoff.io":            {Service: "Liftoff", Role: roleAds, Category: "ads"},
	"fyber.com":             {Service: "Fyber", Role: roleAds, Category: "ads"},
	"bidmachine.io":         {Service: "BidMachine", Role: roleAds, Category: "ads"},
	"smaato.net":            {Service: "Smaato", Role: roleAds, Category: "ads"},
	"pubmatic.com":          {Service: "PubMatic", Role: roleAds, Category: "ads"},
	"doubleclick.net":       {Service: "Google Ads", Role: roleAds, Category: "ads"},
	"googlesyndication.com": {Service: "Google Ads", Role: roleAds, Category: "ads"},
	"googleadservices.com":  {Service: "Google Ads", Role: roleAds, Category: "ads"},
	"admob.com":             {Service: "AdMob", Role: roleAds, Category: "ads"},
	"an.yandex.ru":          {Service: "Yandex Ads", Role: roleAds, Category: "ads"},
	"yandexadexchange.net":  {Service: "Yandex Ads", Role: roleAds, Category: "ads"},
	"adfox.ru":              {Service: "AdFox", Role: roleAds, Category: "ads"},
	"mytarget.mail.ru":      {Service: "myTarget", Role: roleAds, Category: "ads"},
	"ads.tiktok.com":        {Service: "TikTok Ads", Role: roleAds, Category: "ads"},
	"criteo.com":            {Service: "Criteo", Role: roleAds, Category: "ads"},
	"taboola.com":           {Service: "Taboola", Role: roleAds, Category: "ads"},
	"outbrain.com":          {Service: "Outbrain", Role: roleAds, Category: "ads"},
	// Attribution / analytics / crash reporting.
	"adjust.com":                           {Service: "Adjust", Role: roleTelemetry, Category: "ads"},
	"appsflyer.com":                        {Service: "AppsFlyer", Role: roleTelemetry, Category: "ads"},
	"branch.io":                            {Service: "Branch", Role: roleTelemetry, Category: "ads"},
	"kochava.com":                          {Service: "Kochava", Role: roleTelemetry, Category: "ads"},
	"singular.net":                         {Service: "Singular", Role: roleTelemetry, Category: "ads"},
	"amplitude.com":                        {Service: "Amplitude", Role: roleTelemetry, Category: "ads"},
	"mixpanel.com":                         {Service: "Mixpanel", Role: roleTelemetry, Category: "ads"},
	"segment.io":                           {Service: "Segment", Role: roleTelemetry, Category: "ads"},
	"sentry.io":                            {Service: "Sentry", Role: roleTelemetry, Category: "ads"},
	"bugsnag.com":                          {Service: "Bugsnag", Role: roleTelemetry, Category: "ads"},
	"app-measurement.com":                  {Service: "Firebase Analytics", Role: roleTelemetry, Category: "ads"},
	"firebaselogging-pa.googleapis.com":    {Service: "Firebase", Role: roleTelemetry, Category: "ads"},
	"firebaseinstallations.googleapis.com": {Service: "Firebase", Role: roleTelemetry, Category: "ads"},
	"firebaseremoteconfig.googleapis.com":  {Service: "Firebase", Role: roleTelemetry, Category: "ads"},
	"crashlyticsreports-pa.googleapis.com": {Service: "Crashlytics", Role: roleTelemetry, Category: "ads"},
	"google-analytics.com":                 {Service: "Google Analytics", Role: roleTelemetry, Category: "ads"},
	"mc.yandex.ru":                         {Service: "Yandex Metrica", Role: roleTelemetry, Category: "ads"},
	"appmetrica.yandex.net":                {Service: "AppMetrica", Role: roleTelemetry, Category: "ads"},
	"appmetrica.yandex.com":                {Service: "AppMetrica", Role: roleTelemetry, Category: "ads"},
	"analytics.tiktok.com":                 {Service: "TikTok Analytics", Role: roleTelemetry, Category: "ads"},
	"business-api.tiktok.com":              {Service: "TikTok Analytics", Role: roleTelemetry, Category: "ads"},
	// Push transports.
	"push.apple.com": {Service: "Apple Push", Role: rolePush, Category: "apple"},
	// Apple's network requirements distinguish these endpoints from store
	// content and general iCloud services: https://support.apple.com/en-us/101555
	"updates.cdn-apple.com":      {Service: "Apple", Role: roleUpdate, Category: "apple"},
	"updates-http.cdn-apple.com": {Service: "Apple", Role: roleUpdate, Category: "apple"},
	"ocsp.apple.com":             {Service: "Apple", Role: roleSystem, Category: "apple"},
	"ocsp2.apple.com":            {Service: "Apple", Role: roleSystem, Category: "apple"},
	"valid.apple.com":            {Service: "Apple", Role: roleSystem, Category: "apple"},
	"certs.apple.com":            {Service: "Apple", Role: roleSystem, Category: "apple"},
	"crl.apple.com":              {Service: "Apple", Role: roleSystem, Category: "apple"},
	"mtalk.google.com":           {Service: "Google Push (FCM)", Role: rolePush, Category: "google"},
	"fcm.googleapis.com":         {Service: "Google Push (FCM)", Role: rolePush, Category: "google"},
	"push.services.mozilla.com":  {Service: "Mozilla Push", Role: rolePush},
	"notify.windows.com":         {Service: "Windows Push", Role: rolePush, Category: "microsoft"},
	"wns.windows.com":            {Service: "Windows Push", Role: rolePush, Category: "microsoft"},
	// Streaming payload hosts.
	"googlevideo.com":  {Service: "YouTube", Role: roleMedia, Category: "google"},
	"nflxvideo.net":    {Service: "Netflix", Role: roleMedia, Category: "netflix"},
	"ttvnw.net":        {Service: "Twitch", Role: roleMedia, Category: "twitch"},
	"tiktokcdn.com":    {Service: "TikTok", Role: roleMedia, Category: "bytedance"},
	"tiktokcdn-us.com": {Service: "TikTok", Role: roleMedia, Category: "bytedance"},
	"scdn.co":          {Service: "Spotify", Role: roleMedia, Category: "spotify"},
	"strm.yandex.net":  {Service: "Yandex Music/Video", Role: roleMedia, Category: "yandex"},
	"vkuservideo.net":  {Service: "VK Video", Role: roleMedia, Category: "vk"},
	"vkuseraudio.net":  {Service: "VK Music", Role: roleMedia, Category: "vk"},
	// Static edges of known brands.
	"fbcdn.net":             {Service: "Instagram/Facebook", Role: roleCDN, Category: "meta"},
	"cdninstagram.com":      {Service: "Instagram", Role: roleCDN, Category: "meta"},
	"ytimg.com":             {Service: "YouTube", Role: roleCDN, Category: "google"},
	"mzstatic.com":          {Service: "Apple", Role: roleCDN, Category: "apple"},
	"gstatic.com":           {Service: "Google", Role: roleCDN, Category: "google"},
	"googleusercontent.com": {Service: "Google", Role: roleCDN, Category: "google"},
	"yastatic.net":          {Service: "Yandex", Role: roleCDN, Category: "yandex"},
	"userapi.com":           {Service: "VK", Role: roleCDN, Category: "vk"},
	"akamaized.net":         {Service: "Akamai", Role: roleCDN, Category: "cdn"},
	"akamaihd.net":          {Service: "Akamai", Role: roleCDN, Category: "cdn"},
	"cloudfront.net":        {Service: "CloudFront", Role: roleCDN, Category: "aws"},
	// Cloud sync / backup.
	"icloud-content.com":     {Service: "iCloud", Role: roleSync, Category: "apple"},
	"icloud.com":             {Service: "iCloud", Category: "apple"},
	"storage.yandex.net":     {Service: "Yandex Disk", Role: roleSync, Category: "yandex"},
	"disk.yandex.ru":         {Service: "Yandex Disk", Role: roleSync, Category: "yandex"},
	"dropbox.com":            {Service: "Dropbox", Role: roleSync},
	"dropboxusercontent.com": {Service: "Dropbox", Role: roleSync},
	"1drv.com":               {Service: "OneDrive", Role: roleSync, Category: "microsoft"},
	"onedrive.live.com":      {Service: "OneDrive", Role: roleSync, Category: "microsoft"},
	// Encrypted DNS resolvers.
	"dns.google":         {Service: "Google DNS", Role: roleDNS, Category: "dns"},
	"cloudflare-dns.com": {Service: "Cloudflare DNS", Role: roleDNS, Category: "dns"},
	"one.one.one.one":    {Service: "Cloudflare DNS", Role: roleDNS, Category: "dns"},
	"dns.apple.com":      {Service: "Apple DNS", Role: roleDNS, Category: "dns"},
	"dns.adguard.com":    {Service: "AdGuard DNS", Role: roleDNS, Category: "dns"},
	"adguard-dns.com":    {Service: "AdGuard DNS", Role: roleDNS, Category: "dns"},
	"dns.quad9.net":      {Service: "Quad9 DNS", Role: roleDNS, Category: "dns"},
	"nextdns.io":         {Service: "NextDNS", Role: roleDNS, Category: "dns"},
	"doh.opendns.com":    {Service: "OpenDNS", Role: roleDNS, Category: "dns"},
	// Consumer brands whose registrable domain reads badly on its own.
	"whatsapp.net":     {Service: "WhatsApp", Category: "meta"},
	"whatsapp.com":     {Service: "WhatsApp", Category: "meta"},
	"instagram.com":    {Service: "Instagram", Category: "meta"},
	"facebook.com":     {Service: "Facebook", Category: "meta"},
	"t.me":             {Service: "Telegram", Category: "telegram"},
	"telegram.org":     {Service: "Telegram", Category: "telegram"},
	"apple.com":        {Service: "Apple", Category: "apple"},
	"youtube.com":      {Service: "YouTube", Category: "google"},
	"google.com":       {Service: "Google", Category: "google"},
	"googleapis.com":   {Service: "Google APIs", Category: "google"},
	"yandex.ru":        {Service: "Yandex", Category: "yandex"},
	"yandex.net":       {Service: "Yandex", Category: "yandex"},
	"vk.com":           {Service: "VK", Category: "vk"},
	"vk.me":            {Service: "VK", Category: "vk"},
	"tiktok.com":       {Service: "TikTok", Category: "bytedance"},
	"tiktokv.com":      {Service: "TikTok", Category: "bytedance"},
	"fansly.com":       {Service: "Fansly", Category: "fansly"},
	"onlyfans.com":     {Service: "OnlyFans", Category: "work"},
	"wildberries.ru":   {Service: "Wildberries", Category: "wildberries"},
	"ozon.ru":          {Service: "Ozon"},
	"apps.apple.com":   {Service: "App Store", Category: "apple"},
	"itunes.apple.com": {Service: "App Store", Category: "apple"},
	// --- Rules mined from the production VPN (15 days, 12 clients): the hosts
	// that used to fall into cloudflare/aws/cdn/other by volume. Category values
	// here are coarse buckets for the Mix; the service label is what the owner
	// reads.
	// AI assistants — the single largest "other" bucket (chatgpt.com alone was
	// 16.6 % of all TLS handshakes).
	"chatgpt.com":           {Service: "ChatGPT", Category: "ai"},
	"openai.com":            {Service: "ChatGPT", Category: "ai"},
	"api.openai.com":        {Service: "OpenAI API", Category: "ai"},
	"oaistatic.com":         {Service: "ChatGPT", Role: roleCDN, Category: "ai"},
	"oaiusercontent.com":    {Service: "ChatGPT", Category: "ai"},
	"sora.com":              {Service: "Sora", Category: "ai"},
	"claude.ai":             {Service: "Claude", Category: "ai"},
	"claude.com":            {Service: "Claude", Category: "ai"},
	"anthropic.com":         {Service: "Claude", Category: "ai"},
	"api.anthropic.com":     {Service: "Anthropic API", Category: "ai"},
	"claudeusercontent.com": {Service: "Claude", Category: "ai"},
	"deepl.com":             {Service: "DeepL", Category: "ai"},
	// Developer tooling and package registries.
	"github.com":            {Service: "GitHub", Category: "dev"},
	"githubusercontent.com": {Service: "GitHub", Role: roleCDN, Category: "dev"},
	"npmjs.org":             {Service: "npm", Category: "dev"},
	"pypi.org":              {Service: "PyPI", Category: "dev"},
	"docker.com":            {Service: "Docker Hub", Category: "dev"},
	"docker.io":             {Service: "Docker Hub", Category: "dev"},
	"debian.org":            {Service: "Debian apt", Category: "dev"},
	"ubuntu.com":            {Service: "Ubuntu apt", Category: "dev"},
	"nodejs.org":            {Service: "Node.js", Category: "dev"},
	"crates.io":             {Service: "crates.io", Category: "dev"},
	"golang.org":            {Service: "Go", Category: "dev"},
	"trello.com":            {Service: "Trello", Category: "dev"},
	// X / Twitter.
	"twimg.com":   {Service: "X (Twitter)", Role: roleMedia, Category: "twitter"},
	"x.com":       {Service: "X (Twitter)", Category: "twitter"},
	"twitter.com": {Service: "X (Twitter)", Category: "twitter"},
	"t.co":        {Service: "X (Twitter)", Category: "twitter"},
	// The agency's own tools.
	"gosling-agency.ru": {Service: "Agency Hub", Category: "work"},
	"onlymonster.ai":    {Service: "OnlyMonster", Category: "work"},
	"onlyfansapi.com":   {Service: "OnlyFans API", Category: "work"},
	"fbuddy.net":        {Service: "Fansly", Category: "fansly"},
	// Odnoklassniki is VK Group; Pinterest; Zoom is a call.
	"ok.ru":         {Service: "Одноклассники", Category: "vk"},
	"okcdn.ru":      {Service: "Одноклассники", Role: roleMedia, Category: "vk"},
	"pinimg.com":    {Service: "Pinterest", Role: roleCDN, Category: "pinterest"},
	"pinterest.com": {Service: "Pinterest", Category: "pinterest"},
	"zoom.us":       {Service: "Zoom", Category: "calls"},
	"rutube.ru":     {Service: "RuTube", Role: roleMedia},
	// Telegram Desktop/Web reach the DCs through domain fronts seen in production
	// (kws<N>.<front>); the fronts are only ever used for that.
	"stopblocking.co.uk": {Service: "Telegram Web", Category: "telegram"},
	"sadnews.co.uk":      {Service: "Telegram Web", Category: "telegram"},
	"sorokodin.co.uk":    {Service: "Telegram Web", Category: "telegram"},
	"telega.one":         {Service: "Telegram", Category: "telegram"},
	// Google's own static/update edges.
	"gvt1.com":  {Service: "Google", Role: roleCDN, Category: "google"},
	"ggpht.com": {Service: "Google", Role: roleCDN, Category: "google"},
	// Microsoft/Azure blob + CDN.
	"blob.core.windows.net": {Service: "Azure Storage", Role: roleCDN, Category: "microsoft"},
	"azureedge.net":         {Service: "Azure CDN", Role: roleCDN, Category: "microsoft"},
	// Ad SDK / RTB exchanges found only by time-correlation with AppLovin and
	// Vungle traffic on production phones (they never appear alone).
	"cloud.unity3d.com":    {Service: "Unity Cloud", Role: roleTelemetry, Category: "ads"},
	"rayjump.com":          {Service: "Mintegral", Role: roleAds, Category: "ads"},
	"mtgglobals.com":       {Service: "Mintegral", Role: roleAds, Category: "ads"},
	"tiktokpangle.com":     {Service: "Pangle", Role: roleAds, Category: "ads"},
	"liftoff-creatives.io": {Service: "Liftoff", Role: roleAds, Category: "ads"},
	"kayzen.io":            {Service: "Kayzen (RTB)", Role: roleAds, Category: "ads"},
	"smadex.com":           {Service: "Smadex (RTB)", Role: roleAds, Category: "ads"},
	"zmaticoo.com":         {Service: "Zmaticoo (RTB)", Role: roleAds, Category: "ads"},
	"rtbwave.com":          {Service: "RTB exchange", Role: roleAds, Category: "ads"},
	"openrtbx.com":         {Service: "RTB exchange", Role: roleAds, Category: "ads"},
	"tpbid.com":            {Service: "RTB exchange", Role: roleAds, Category: "ads"},
	"liftyad.xyz":          {Service: "RTB exchange", Role: roleAds, Category: "ads"},
	"xmoky.tech":           {Service: "RTB exchange", Role: roleAds, Category: "ads"},
	"bytegle.tech":         {Service: "RTB exchange", Role: roleAds, Category: "ads"},
	"botman.ninja":         {Service: "RTB exchange", Role: roleAds, Category: "ads"},
	"rtb-adbite.com":       {Service: "RTB exchange", Role: roleAds, Category: "ads"},
	"empact.digital":       {Service: "RTB exchange", Role: roleAds, Category: "ads"},
	"surfer.media":         {Service: "RTB exchange", Role: roleAds, Category: "ads"},
	"personaly.bid":        {Service: "RTB exchange", Role: roleAds, Category: "ads"},
	"sonicsads.com":        {Service: "RTB exchange", Role: roleAds, Category: "ads"},
	"cdngtc.com":           {Service: "RTB exchange", Role: roleAds, Category: "ads"},
	"axon.ai":              {Service: "AppLovin Axon", Role: roleAds, Category: "ads"},
	"aarki.net":            {Service: "Aarki (RTB)", Role: roleAds, Category: "ads"},
	"smartrotation2.com":   {Service: "RTB exchange", Role: roleAds, Category: "ads"},
	"smartprelanding.com":  {Service: "RTB exchange", Role: roleAds, Category: "ads"},
	"app-ads-services.com": {Service: "RTB exchange", Role: roleAds, Category: "ads"},
	"mediation.goog":       {Service: "Google Ad Mediation", Role: roleAds, Category: "ads"},
	"ad.mail.ru":           {Service: "myTarget", Role: roleAds, Category: "ads"},
	"rs.mail.ru":           {Service: "myTarget", Role: roleAds, Category: "ads"},
	"rv.mail.ru":           {Service: "myTarget", Role: roleAds, Category: "ads"},
	"buzzoola.com":         {Service: "Buzzoola", Role: roleAds, Category: "ads"},
	"weborama.fr":          {Service: "Weborama", Role: roleAds, Category: "ads"},
	"appsflyersdk.com":     {Service: "AppsFlyer", Role: roleTelemetry, Category: "ads"},
	// Analytics / crash / product-telemetry SaaS (work telemetry on laptops,
	// app SDKs on phones — either way "an app is running", not a person's act).
	"datadoghq.com":         {Service: "Datadog", Role: roleTelemetry, Category: "ads"},
	"posthog.com":           {Service: "PostHog", Role: roleTelemetry, Category: "ads"},
	"nr-data.net":           {Service: "New Relic", Role: roleTelemetry, Category: "ads"},
	"clevertap-prod.com":    {Service: "CleverTap", Role: roleTelemetry, Category: "ads"},
	"onesignal.com":         {Service: "OneSignal", Role: rolePush},
	"revenuecat.com":        {Service: "RevenueCat", Role: roleTelemetry, Category: "ads"},
	"googletagmanager.com":  {Service: "Google Tag Manager", Role: roleTelemetry, Category: "ads"},
	"tns-counter.ru":        {Service: "TNS Counter", Role: roleTelemetry, Category: "ads"},
	"top100.ru":             {Service: "Rambler Top-100", Role: roleTelemetry, Category: "ads"},
	"uxfeedback.ru":         {Service: "UX Feedback", Role: roleTelemetry, Category: "ads"},
	"apptracer.ru":          {Service: "AppTracer", Role: roleTelemetry, Category: "ads"},
	"analytics.picsart.com": {Service: "Picsart", Role: roleTelemetry},
	"capcut.com":            {Service: "CapCut"},
	"capcutapi.com":         {Service: "CapCut"},
	"widgetable.net":        {Service: "Widgetable"},
	"hely.tech":             {Service: "Hely"},
	"fitnessonlineapp.com":  {Service: "Fitness Online"},
	"tbank.ru":              {Service: "Т-Банк"},
	"tinkoff.ru":            {Service: "Т-Банк"},
	"sber.ru":               {Service: "Сбер"},
	"bybit.com":             {Service: "Bybit"},
	"1password.com":         {Service: "1Password"},
	"magnit.ru":             {Service: "Магнит"},
	"samokat.ru":            {Service: "Самокат"},
	"2gis.ru":               {Service: "2ГИС"},
	"flowwow.com":           {Service: "Flowwow"},
	"avito.ru":              {Service: "Авито"},
	"avito.st":              {Service: "Авито", Role: roleCDN},
	"wbcontent.net":         {Service: "Wildberries", Role: roleCDN, Category: "wildberries"},
	"wbbasket.ru":           {Service: "Wildberries", Role: roleCDN, Category: "wildberries"},
	"vkuser.net":            {Service: "VK", Role: roleCDN, Category: "vk"},
	"vkuserphoto.ru":        {Service: "VK", Role: roleCDN, Category: "vk"},
	"vk.ru":                 {Service: "VK", Category: "vk"},
	"tiktokcdn-eu.com":      {Service: "TikTok", Role: roleMedia, Category: "bytedance"},
	"ibyteimg.com":          {Service: "CapCut/TikTok", Role: roleCDN, Category: "bytedance"},
	"cdn-apple.com":         {Service: "Apple", Role: roleCDN, Category: "apple"},
	"apple-dns.net":         {Service: "Apple", Role: roleCDN, Category: "apple"},
	"aaplimg.com":           {Service: "Apple", Role: roleCDN, Category: "apple"},
	"gateway.icloud.com":    {Service: "iCloud", Category: "apple"},
	// Brand hosts whose names carry no switch substring; the pin keeps them
	// with their brand instead of "other" (P1 of the 2026-09-14 review).
	"messenger.com":      {Service: "Messenger", Category: "meta"},
	"fb.com":             {Service: "Facebook", Category: "meta"},
	"fbsbx.com":          {Service: "Facebook", Role: roleCDN, Category: "meta"},
	"threads.net":        {Service: "Threads", Category: "meta"},
	"apple-cloudkit.com": {Service: "iCloud", Category: "apple"},
	"apple-mapkit.com":   {Service: "Apple Maps", Category: "apple"},
	"kinopoisk.ru":       {Service: "Кинопоиск", Role: roleMedia, Category: "yandex"},
	"dzen.ru":            {Service: "Дзен", Category: "yandex"},
	// Third-party infrastructure by name: never a session leader, keeps its
	// infra category so the Mix still shows "whose backbone".
	"cloudflare.com":     {Service: "Cloudflare", Role: roleCDN, Category: "cloudflare"},
	"cloudflare-ech.com": {Service: "Cloudflare", Role: roleCDN, Category: "cloudflare"},
	"amazonaws.com":      {Service: "AWS", Role: roleCDN, Category: "aws"},
}

// activeServiceRules is the merged builtin+override view, swapped atomically
// under the mutex because loadAliasConfig may install overrides while request
// goroutines resolve names (the same discipline as activeTargetNames).
var (
	serviceRulesMu     sync.RWMutex
	activeServiceRules = builtinServiceRules
)

// setServiceRuleOverrides merges clients.yaml `services:` on top of the builtin
// table. An all-empty rule removes a builtin entry; nil restores pure defaults.
func setServiceRuleOverrides(overrides map[string]serviceRule) {
	merged := make(map[string]serviceRule, len(builtinServiceRules)+len(overrides))
	for k, v := range builtinServiceRules {
		merged[k] = v
	}
	for k, v := range overrides {
		k = normalizeHost(k)
		if k == "" {
			continue
		}
		v.Service = strings.TrimSpace(v.Service)
		v.Role = strings.ToLower(strings.TrimSpace(v.Role))
		v.Category = strings.ToLower(strings.TrimSpace(v.Category))
		if v == (serviceRule{}) {
			delete(merged, k)
			continue
		}
		merged[k] = v
	}
	serviceRulesMu.Lock()
	activeServiceRules = merged
	serviceRulesMu.Unlock()
}

// normalizeHost lowercases, trims whitespace and the trailing dot, and strips a
// leading '.' so ".example.com" and "example.com" name the same suffix.
func normalizeHost(h string) string {
	h = strings.ToLower(strings.TrimSpace(h))
	h = strings.TrimSuffix(h, ".")
	h = strings.TrimPrefix(h, ".")
	return h
}

// lookupServiceRule finds the most specific rule for host: the host itself,
// then each parent suffix. Bare IPs never match.
func lookupServiceRule(host string) (serviceRule, bool) {
	h := normalizeHost(host)
	if h == "" || net.ParseIP(h) != nil {
		return serviceRule{}, false
	}
	return lookupServiceRuleHost(h)
}

// serviceRuleCategoryForHost is the capture hot-path entry: the caller has
// already lowercased h and proved it is not an IP, so no normalization or
// parse runs per flow.
func serviceRuleCategoryForHost(h string) string {
	if r, ok := lookupServiceRuleHost(strings.TrimSuffix(h, ".")); ok {
		return r.Category
	}
	return ""
}

// lookupServiceRuleHost walks h, then each parent suffix, over the active
// table. Label-safe: "notx.com" never reaches the "x.com" rule.
func lookupServiceRuleHost(h string) (serviceRule, bool) {
	serviceRulesMu.RLock()
	table := activeServiceRules
	serviceRulesMu.RUnlock()
	for {
		if r, ok := table[h]; ok {
			return r, true
		}
		i := strings.IndexByte(h, '.')
		if i < 0 {
			return serviceRule{}, false
		}
		h = h[i+1:]
	}
}

// registrableDomain returns the eTLD+1 of host ("upload.picsart.com" →
// "picsart.com", "foo.co.uk" → "foo.co.uk"). Falls back to the host itself
// when the public-suffix list cannot split it (a public suffix, a single label,
// an internal name). Empty for IPs and empty input.
func registrableDomain(host string) string {
	h := normalizeHost(host)
	if h == "" || net.ParseIP(h) != nil {
		return ""
	}
	if d, err := publicsuffix.EffectiveTLDPlusOne(h); err == nil {
		return d
	}
	return h
}

// targetService names WHO the client talks to: the rule's label if any, else
// the registrable domain. Empty for bare IPs (the caller has org/PTR for
// those) so the UI never invents a name.
func targetService(host string) string {
	if r, ok := lookupServiceRule(host); ok && r.Service != "" {
		return r.Service
	}
	return registrableDomain(host)
}

// targetRole names WHAT KIND of endpoint host is, or "" when the table has no
// unambiguous answer. Private Relay masks are a proxy regardless of the table.
func targetRole(host string) string {
	if isPrivateRelayName(normalizeHost(host)) {
		return roleProxy
	}
	if r, ok := lookupServiceRule(host); ok {
		return r.Role
	}
	return ""
}

// targetRuleCategory is the capture-time category a rule pins for host ("" when
// the rule is silent and the classic categorize switch decides).
func targetRuleCategory(host string) string {
	if r, ok := lookupServiceRule(host); ok {
		return r.Category
	}
	return ""
}

// Direction hint thresholds: below directionMinBytes the ratio is noise
// (handshakes, keepalives); above it a 3:1 skew is a real upload or download.
const (
	directionMinBytes = 256 << 10
	directionSkew     = 3
)

// directionHint reads a flow's byte skew: "upload" when the client sent ≥3× what
// it received (content going out — a photo upload, a backup), "download" for the
// mirror image (media coming in), "" for balanced chatter or tiny flows. The
// ~5 % GSO/GRO undercount does not move a 3:1 ratio.
func directionHint(up, down uint64) string {
	if up+down < directionMinBytes {
		return ""
	}
	switch {
	case up >= directionSkew*down:
		return "upload"
	case down >= directionSkew*up:
		return "download"
	}
	return ""
}
