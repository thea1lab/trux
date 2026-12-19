package ir

import "fmt"

func extractDeferArgs(action Stmt) ([]Expr, error) {
	var args []Expr
	take := func(slot *Expr) {
		if slot == nil || *slot == nil {
			return
		}
		orig := *slot
		idx := len(args)
		args = append(args, orig)
		*slot = &DeferArgExpr{Index: idx, Typ: orig.Type(), Origin: orig.Ownership()}
	}
	takeSlice := func(items []Expr) {
		for i := range items {
			take(&items[i])
		}
	}

	switch s := action.(type) {
	case *PrintStmt:
		takeSlice(s.Args)
	case *AssertStmt:
		take(&s.Condition)
		take(&s.Message)
	case *AppendStmt:
		take(&s.List)
		take(&s.Value)
	case *ReserveStmt:
		take(&s.List)
		take(&s.Capacity)
	case *DeleteStmt:
		take(&s.Map)
		take(&s.Key)
	case *GPUCopyStmt:
		take(&s.First)
		take(&s.Second)
	case *GPUFreeStmt:
		take(&s.Buffer)
	case *GPUSyncStmt, *GPUStreamStmt:
	case *GPUMountStmt:
		take(&s.Path)
	case *GPUWorkspaceStmt:
		take(&s.Name)
		take(&s.Count)
	case *GPULaunchStmt:
		takeSlice(s.Dims)
		takeSlice(s.Args)
	case *TimeSleepStmt:
		take(&s.Millis)
	case *HTTPSetStmt:
		take(&s.Request)
		take(&s.Key)
		take(&s.Val)
	case *HTTPSetHeaderStmt:
		take(&s.Request)
		take(&s.Name)
		take(&s.Val)
	case *HTTPTextStmt:
		take(&s.Request)
		take(&s.Status)
		take(&s.Body)
	case *HTTPJSONStmt:
		take(&s.Request)
		take(&s.Status)
		take(&s.Body)
	case *HTTPStatusStmt:
		take(&s.Request)
		take(&s.Status)
	case *HTTPRespondStmt:
		take(&s.Request)
		take(&s.Status)
		take(&s.ContentType)
		take(&s.Body)
	case *WriteFileStmt:
		take(&s.Path)
		take(&s.Contents)
	case *WriteCSVStmt:
		take(&s.Path)
		take(&s.Cells)
		take(&s.Columns)
	case *WritePPMStmt:
		take(&s.Path)
		take(&s.Width)
		take(&s.Height)
		take(&s.Pixels)
	case *ExprStmt:
		switch e := s.Expr.(type) {
		case *CallExpr:
			take(&e.Callback)
			takeSlice(e.Args)
		case *ListRemoveExpr:
			take(&e.List)
			take(&e.Index)
		case *PopExpr:
			take(&e.List)
		case *RemoveExpr:
			take(&e.Path)
		case *CreateDirExpr:
			take(&e.Path)
		case *WriteFileExpr:
			take(&e.Path)
			take(&e.Contents)
		case *WriteCSVExpr:
			take(&e.Path)
			take(&e.Cells)
			take(&e.Columns)
		case *WritePPMExpr:
			take(&e.Path)
			take(&e.Width)
			take(&e.Height)
			take(&e.Pixels)
		case *ReadFileExpr:
			take(&e.Path)
		case *ReadDirExpr:
			take(&e.Path)
		case *ReadCSVExpr:
			take(&e.Path)
			take(&e.Columns)
		case *ReadPPMExpr:
			take(&e.Path)
		case *PathQueryExpr:
			take(&e.Path)
		case *SQLiteCallExpr:
			takeSlice(e.Args)
		case *JSONCallExpr:
			takeSlice(e.Args)
		case *JWTCallExpr:
			takeSlice(e.Args)
		case *StringsCallExpr:
			takeSlice(e.Args)
		case *StrconvCallExpr:
			takeSlice(e.Args)
		case *FmtCallExpr:
			takeSlice(e.Args)
		case *OSCallExpr:
			takeSlice(e.Args)
		case *BytesCallExpr:
			takeSlice(e.Args)
		case *SortCallExpr:
			takeSlice(e.Args)
		case *RandCallExpr:
			takeSlice(e.Args)
		case *TestingCallExpr:
			takeSlice(e.Args)
		case *NetCallExpr:
			takeSlice(e.Args)
		case *MathCallExpr:
			take(&e.Arg)
		case *ErrorsNewExpr:
			take(&e.Message)
		case *ErrorsMessageExpr:
			take(&e.Err)
		case *CloneExpr:
			take(&e.Value)
		case *LenExpr:
			take(&e.Value)
		case *CapExpr:
			take(&e.Value)
		case *KeysExpr:
			take(&e.Map)
		case *ValuesExpr:
			take(&e.Map)
		case *GPUAllocExpr:
			take(&e.Len)
		case *TensorExpr:
			takeSlice(e.Args)
		case *GPUViewExpr:
			take(&e.Buffer)
			take(&e.Start)
			take(&e.End)
		case *GPUReduceExpr:
			take(&e.Buffer)
		case *GPUFromExpr:
			take(&e.Host)
		case *TimeNowExpr, *EnvExpr, *ReadLineExpr, *ReadIntExpr, *ReadFloatExpr, *ReadBoolExpr:
		default:
			return nil, fmt.Errorf("unsupported deferred expression %T", e)
		}
	default:
		return nil, fmt.Errorf("unsupported deferred statement %T", s)
	}
	return args, nil
}
