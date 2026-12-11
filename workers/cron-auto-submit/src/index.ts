// Pengganti pg_cron di Supabase: ping endpoint cron backend AlgoHub.
// auto-submit  tiap 1 menit  -> POST /api/cron/auto-submit
// rumpang      tiap 30 menit -> POST /api/cron/praktikum/rumpang
// Keduanya dijaga header X-Cron-Secret (env CRON_SECRET, samakan dengan backend).

interface Env {
  CRON_SECRET?: string;
  API_BASE_URL?: string;
}

async function ping(env: Env, path: string): Promise<void> {
  const base = (env.API_BASE_URL ?? "https://api.algohub.web.id").replace(/\/$/, "");
  const res = await fetch(`${base}${path}`, {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      "X-Cron-Secret": env.CRON_SECRET ?? "",
    },
    body: "{}",
  });
  if (!res.ok) {
    console.error(`cron ${path} gagal: HTTP ${res.status}`);
  }
}

export default {
  async scheduled(event: ScheduledEvent, env: Env, ctx: ExecutionContext): Promise<void> {
    const rumpang = event.cron.trim() === "*/30 * * * *";
    ctx.waitUntil(ping(env, rumpang ? "/api/cron/praktikum/rumpang" : "/api/cron/auto-submit"));
    // Pada menit :00 kedua trigger jalan; Cloudflare mengirim satu event per
    // jadwal yang cocok, jadi rumpang pada menit :00 ikut terpicu sebagai
    // event "* * * * *" juga — tidak masalah, auto-submit memang tiap menit.
  },
};
