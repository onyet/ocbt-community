export function csrf() {
  return decodeURIComponent(
    document.cookie
      .split("; ")
      .find((v) => v.startsWith("ocbt_csrf="))
      ?.split("=")[1] || "",
  );
}

export function examClientId() {
  const key = "ocbt-exam-client-id";
  let id = localStorage.getItem(key);
  if (!id) {
    id =
      window.crypto?.randomUUID?.() ||
      `${Date.now()}-${Math.random().toString(36).slice(2)}`;
    localStorage.setItem(key, id);
  }
  return id;
}
