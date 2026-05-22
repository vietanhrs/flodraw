export const authPath = (
  pathname: "/login" | "/signup",
  searchParams: URLSearchParams
) => {
  const params = new URLSearchParams();
  const returnTo = searchParams.get("returnTo");
  const inviteToken = searchParams.get("inviteToken");

  if (returnTo) params.set("returnTo", returnTo);
  if (inviteToken) params.set("inviteToken", inviteToken);

  const query = params.toString();
  return query ? `${pathname}?${query}` : pathname;
};
