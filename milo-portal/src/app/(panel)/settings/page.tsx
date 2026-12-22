import { AuditLogSection } from "@/features/settings/components/ui/AuditLogSection";
import { SettingsSection } from "@/features/settings/components/ui/SettingsSection";

export default function SettingsPage() {
  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-xl font-semibold text-slate-900">Pengaturan</h1>
        <p className="text-sm text-slate-500">
          Konfigurasi aplikasi dan jejak aktivitas admin
        </p>
      </div>
      <SettingsSection />
      <AuditLogSection />
    </div>
  );
}
