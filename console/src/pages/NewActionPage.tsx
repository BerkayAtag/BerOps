import { useEffect } from "react";
import { useLocation, useNavigate } from "react-router";
import { useActionWindows } from "../components/windowContext";

/** /aksiyonlar/yeni adresi: pencereyi sorgu parametreleriyle açar ve işler listesine döner. */
export function NewActionPage() {
  const { search, key } = useLocation();
  const windows = useActionWindows();
  const navigate = useNavigate();
  useEffect(() => {
    windows?.open(search.slice(1), key + search);
    void navigate("/aksiyonlar", { replace: true });
  }, [windows, search, key, navigate]);
  return null;
}
