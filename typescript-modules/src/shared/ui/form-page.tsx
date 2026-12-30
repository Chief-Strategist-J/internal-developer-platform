"use client";

import { Modal, type ModalProps } from "@mantine/core";
import { IconArrowLeft } from "@tabler/icons-react";

/** An add or edit form as a full page: the standard dialog, full screen, with a back button and a centred column. */
export function FormPage({ children, centered: _centered, size: _size, wide, ...rest }: ModalProps & { readonly wide?: boolean }) {
  return (
    <Modal
      {...rest}
      fullScreen
      transitionProps={{ transition: "fade", duration: 150 }}
      classNames={{ content: "form-page", header: "form-page-header", title: "form-page-title", close: "form-page-back", body: "form-page-body" }}
      closeButtonProps={{ "aria-label": "Back", icon: <IconArrowLeft size={18} aria-hidden="true" /> }}
    >
      <div className={wide ? "form-page-column form-page-card form-page-wide" : "form-page-column form-page-card"}>{children}</div>
    </Modal>
  );
}
