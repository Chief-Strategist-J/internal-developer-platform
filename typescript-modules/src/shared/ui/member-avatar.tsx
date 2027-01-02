"use client";

import { useEffect, useState } from "react";
import { Avatar, type AvatarProps } from "@mantine/core";

/** Photo of a member, or their initials. Pass photoUrl only when a photo exists; it is fetched with the token. */
export function MemberAvatar({ name, photoUrl, token, size }: { readonly name: string; readonly photoUrl?: string; readonly token: string; readonly size?: AvatarProps["size"] }) {
  const [src, setSrc] = useState<string | null>(null);

  useEffect(() => {
    if (!photoUrl || !token) return;
    let live = true;
    let objectUrl = "";
    fetch(photoUrl, { headers: { Authorization: `Bearer ${token}` } })
      .then((res) => (res.ok ? res.blob() : null))
      .then((blob) => {
        if (!live || !blob) return;
        objectUrl = URL.createObjectURL(blob);
        setSrc(objectUrl);
      })
      .catch(() => undefined);
    return () => {
      live = false;
      if (objectUrl) URL.revokeObjectURL(objectUrl);
      setSrc(null);
    };
  }, [photoUrl, token]);

  return <Avatar src={src} name={name} alt={name} color="initials" radius="xl" size={size} />;
}
