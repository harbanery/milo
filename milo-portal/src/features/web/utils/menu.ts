import {
  BookOpen,
  Database,
  LayoutDashboard,
  MessagesSquare,
  Settings,
  Tags,
  Zap,
  type LucideIcon,
} from "lucide-react";

export interface MenuLink {
  label: string;
  href: string;
  icon: LucideIcon;
}

export type MenuNode =
  | { kind: "link"; label: string; href: string; icon: LucideIcon }
  | { kind: "group"; label: string; icon: LucideIcon; children: MenuLink[] };

export const panelMenu: MenuNode[] = [
  { kind: "link", label: "Dashboard", href: "/", icon: LayoutDashboard },
  { kind: "link", label: "Knowledge Base", href: "/knowledge", icon: BookOpen },
  { kind: "link", label: "Percakapan", href: "/conversations", icon: MessagesSquare },
  {
    kind: "group",
    label: "Master Data",
    icon: Database,
    children: [
      { label: "Kategori", href: "/master/category", icon: Tags },
      { label: "Chat Cepat", href: "/master/quick-chat", icon: Zap },
    ],
  },
  { kind: "link", label: "Pengaturan", href: "/settings", icon: Settings },
];

export function isMenuLinkActive(href: string, pathname: string): boolean {
  if (href === "/") return pathname === "/";
  return pathname === href || pathname.startsWith(`${href}/`);
}

export function findMenuTitle(pathname: string): string {
  for (const node of panelMenu) {
    if (node.kind === "link") {
      if (isMenuLinkActive(node.href, pathname)) return node.label;
    } else {
      for (const child of node.children) {
        if (isMenuLinkActive(child.href, pathname)) return child.label;
      }
    }
  }
  return "Dashboard";
}
