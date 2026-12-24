import { useNavigate } from "react-router";
import { CREATED_STATE } from "./recordState";

export const useOpenCreated = (listPath: string): ((id: number) => void) => {
  const navigate = useNavigate();
  return (id) => {
    void navigate(`${listPath}/${String(id)}`, {
      replace: true,
      state: CREATED_STATE,
      flushSync: true,
    });
  };
};
