"use client";

import { motion, useReducedMotion } from "framer-motion";

export function MotionSection({ children, className = "", delay = 0 }) {
  const prefersReduced = useReducedMotion();

  if (prefersReduced) {
    return <div className={className}>{children}</div>;
  }

  return (
    <motion.div
      initial={{ opacity: 0, y: 8 }}
      animate={{ opacity: 1, y: 0 }}
      transition={{ duration: 0.24, delay, ease: "easeOut" }}
      className={className}
    >
      {children}
    </motion.div>
  );
}
