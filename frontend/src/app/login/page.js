import { redirect } from "next/navigation";
import { LoginForm } from "@/components/LoginForm";
import { getServerSession } from "@/lib/server-session";

export const dynamic = "force-dynamic";

export default async function LoginPage() {
  const { user } = await getServerSession();
  if (user) {
    redirect("/");
  }
  return <LoginForm />;
}
