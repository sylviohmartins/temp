import contextlib
import importlib.machinery
import importlib.util
import io
import json
import os
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch, Mock

path = Path(__file__).resolve().parent / 'gitlab'
loader = importlib.machinery.SourceFileLoader('gitlab_wrapper', str(path))
spec = importlib.util.spec_from_loader(loader.name, loader)
g = importlib.util.module_from_spec(spec)
loader.exec_module(g)


def args(*values):
    return g.parser_for().parse_args(values)


def preview(func, a):
    with contextlib.redirect_stdout(io.StringIO()) as out:
        func(a)
    return json.loads(out.getvalue())


class ContractTests(unittest.TestCase):
    def test_parser_rejects_api_and_extra_options(self):
        for argv in [('api','projects/1'), ('milestone','delete'), ('qa','upload','--host','evil','tc-1-001-a.txt'), ('milestone','update','--iid','-1'), ('label','create','--name','test','--color','#000000','--delete')]:
            with self.subTest(argv=argv), contextlib.redirect_stderr(io.StringIO()), self.assertRaises(SystemExit):
                args(*argv)

    def test_preview_binds_operation_and_fields(self):
        a=args('milestone','create','--title','[Host] Teste')
        result=preview(lambda a:g.plan(a,None,{'title':a.title}),a)
        a.apply=True; a.expect=result['expect']; a.title='Outro'
        with contextlib.redirect_stderr(io.StringIO()), self.assertRaises(ValueError):
            g.plan(a,None,{'title':a.title})

    def test_preview_stale_state_rejected(self):
        a=args('milestone','update','--iid','11','--title','Novo')
        result=preview(lambda a:g.plan(a,{'state':'active'},{'title':'Novo'}),a)
        a.apply=True; a.expect=result['expect']
        with contextlib.redirect_stderr(io.StringIO()), self.assertRaises(ValueError):
            g.plan(a,{'state':'closed'},{'title':'Novo'})

    def test_quick_actions_and_control_chars(self):
        for value in ['/merge', 'ok\n  /approve', 'text\x1b', '\u200b/merge']:
            with self.subTest(value=value), self.assertRaises(ValueError):
                g.validate_text(value,100)

    def test_api_uses_fixed_args_json_stdin_and_clean_env(self):
        with patch.object(g,'protected_chain'), patch.object(g.subprocess,'run',return_value=Mock(stdout='{"ok":true}')) as run, patch.dict(os.environ,{'GLAB_TOKEN':'secret','GITLAB_API_HOST':'evil','LD_PRELOAD':'bad'},clear=False):
            self.assertEqual(g.project_api('PUT','/milestones/77',data={'title':'@/etc/passwd; rm x'}),{'ok':True})
        call=run.call_args
        self.assertEqual(call.args[0], [str(g.GLAB),'api','--hostname',g.HOST,'--method','PUT',f'projects/{g.PROJECT}/milestones/77','--input','-'])
        self.assertEqual(json.loads(call.kwargs['input'])['title'],'@/etc/passwd; rm x')
        for key in ('GLAB_TOKEN','LD_PRELOAD'):
            self.assertNotIn(key,call.kwargs['env'])
        self.assertEqual(call.kwargs['env']['GITLAB_API_HOST'],g.HOST)
        self.assertNotIn('shell',call.kwargs)

    def test_wrong_project(self):
        with patch.object(g,'project_api',return_value={'id':1,'path_with_namespace':'wrong'}), self.assertRaises(ValueError):g.check_project()

    def test_pagination_and_ambiguity(self):
        with patch.object(g,'project_api',side_effect=[[{'iid':i} for i in range(100)],[{'iid':100}]]) as api:
            self.assertEqual(len(list(g.rows('/milestones'))),101)
            self.assertIn('page=2',api.call_args.args[1])
        with self.assertRaises(ValueError):g.one([1,1],lambda v:v==1)

    def test_milestone_create_preview_and_apply(self):
        a=args('milestone','create','--title','[Host] Teste','--description','Descrição')
        row={'id':123,'iid':17,'project_id':g.PROJECT,'title':a.title,'description':a.description,'state':'active'}
        with patch.object(g,'rows',return_value=[]), patch.object(g,'project_api') as api:
            p=preview(g.milestone,a);api.assert_not_called()
            a.apply=True;a.expect=p['expect'];api.side_effect=[row,row]
            with contextlib.redirect_stdout(io.StringIO()),contextlib.redirect_stderr(io.StringIO()):g.milestone(a)
            self.assertEqual(api.call_args_list[0].args,('POST','/milestones'))
            self.assertEqual(api.call_args_list[1].args,('GET','/milestones/123'))

    def test_milestone_existing_same_and_conflicting(self):
        a=args('milestone','create','--title','Existing','--description','same')
        row={'id':123,'iid':17,'project_id':g.PROJECT,'title':'Existing','description':'same','state':'active'}
        with patch.object(g,'rows',return_value=[row]),patch.object(g,'project_api') as api:
            self.assertEqual(preview(g.milestone,a)['resultado'],'já existe')
            a.description='different'
            with self.assertRaises(ValueError):g.milestone(a)
            api.assert_not_called()

    def test_milestone_update_iid_to_id(self):
        a=args('milestone','update','--iid','11','--state','closed')
        row={'id':7784416,'iid':11,'project_id':g.PROJECT,'title':'Host','state':'active'}
        with patch.object(g,'rows',return_value=[row]),patch.object(g,'project_api') as api:
            p=preview(g.milestone,a);api.assert_not_called();a.apply=True;a.expect=p['expect']
            api.side_effect=[dict(row,state='closed'),dict(row,state='closed')]
            with contextlib.redirect_stdout(io.StringIO()),contextlib.redirect_stderr(io.StringIO()):g.milestone(a)
            self.assertEqual(api.call_args_list[0].args,('PUT','/milestones/7784416'))
            self.assertEqual(api.call_args_list[0].kwargs['data'],{'state_event':'close'})

    def test_milestone_invalid_dates(self):
        a=args('milestone','create','--title','Title','--start-date','2026-12-31','--due-date','2026-12-01')
        with patch.object(g,'rows',return_value=[]),self.assertRaises(ValueError):g.milestone(a)

    def test_label_create_and_update(self):
        for action,initial,opts in [('create',[],('POST','/labels')),('update',[{'id':1,'name':'area::host','color':'#000000','description':'old'}],('PUT','/labels/1'))]:
            with self.subTest(action=action):
                a=args('label',action,'--name','area::host','--color','#123456','--description','new')
                after=[{'id':1,'name':'area::host','color':'#123456','description':'new'}]
                with patch.object(g,'rows',return_value=initial),patch.object(g,'project_api') as api:
                    p=preview(g.label,a);api.assert_not_called();a.apply=True;a.expect=p['expect']
                    with patch.object(g,'rows',side_effect=[initial,after]),contextlib.redirect_stdout(io.StringIO()),contextlib.redirect_stderr(io.StringIO()):g.label(a)
                    self.assertEqual(api.call_args.args,opts)

    def test_bad_label(self):
        a=args('label','create','--name','../bad','--color','#123456')
        with self.assertRaises(ValueError):g.label(a)

    def test_staged_name_restrictions(self):
        for name in ['/etc/passwd','../tc-1-001-a.txt','tc-1-001-a.txt;rm','-a.txt']:
            with self.subTest(name=name),self.assertRaises(ValueError):g.staged(name,g.EVIDENCE)

    def test_protected_rejects_symlink_writable_nonroot(self):
        with tempfile.TemporaryDirectory() as temp:
            root=Path(temp);file=root/'a';file.write_text('test');file.chmod(0o666)
            link=root/'link';link.symlink_to(file)
            for p in (file,link):
                with self.assertRaises(ValueError):g.protected(p)
            with patch.object(Path,'lstat',return_value=Mock(st_mode=0o100644,st_uid=1000)):
                with self.assertRaises(ValueError):g.protected(file)

    def test_upload_preview_apply_format_and_hash(self):
        with tempfile.TemporaryDirectory() as temp:
            root=Path(temp);files=[root/'tc-85-001-terminal.png',root/'tc-85-002-data.json']
            for f in files:f.write_bytes(b'test')
            a=args('qa','upload',*(f.name for f in files))
            with patch.object(g,'staged',side_effect=lambda n,p:root/n),patch.object(g,'check_project'),patch.object(g,'project_api',return_value={'url':'/uploads/'+'a'*32+'/file'}) as api:
                p=preview(g.qa_upload,a);api.assert_not_called();a.apply=True;a.expect=p['expect']
                with contextlib.redirect_stdout(io.StringIO()) as out,contextlib.redirect_stderr(io.StringIO()):g.qa_upload(a)
                self.assertTrue(out.getvalue().splitlines()[0].startswith('!['));self.assertTrue(out.getvalue().splitlines()[1].startswith('['))
                files[0].write_bytes(b'changed')
                with contextlib.redirect_stderr(io.StringIO()), self.assertRaises(ValueError):g.qa_upload(a)

    def test_upload_rejects_invalid_url(self):
        with tempfile.TemporaryDirectory() as temp:
            f=Path(temp)/'tc-85-001-test.txt';f.write_text('test')
            a=args('qa','upload',f.name)
            with patch.object(g,'staged',return_value=f),patch.object(g,'check_project'),patch.object(g,'project_api',return_value={'url':'https://evil.invalid/file'}):
                p=preview(g.qa_upload,a);a.apply=True;a.expect=p['expect']
                with contextlib.redirect_stderr(io.StringIO()),self.assertRaises(RuntimeError):g.qa_upload(a)

    def test_qa_note_own_existing_only_and_verify(self):
        a=args('qa','note-update','--mr','2','--note','123','--file','qa-mr-2.md')
        current={'id':123,'system':False,'author':{'id':7},'body':'## Homologação funcional\nAntigo','updated_at':'date'}
        body='## Validação funcional\nNovo\n'
        with tempfile.TemporaryDirectory() as temp:
            f=Path(temp)/a.file;f.write_text(body)
            with patch.object(g,'staged',return_value=f),patch.object(g,'api',return_value={'id':7}),patch.object(g,'project_api',return_value=current) as api:
                p=preview(g.qa_note,a);a.apply=True;a.expect=p['expect'];api.side_effect=[current,dict(current,body=body),dict(current,body=body)]
                with contextlib.redirect_stdout(io.StringIO()),contextlib.redirect_stderr(io.StringIO()):g.qa_note(a)
                self.assertEqual(api.call_args_list[-2].args,('PUT','/merge_requests/2/notes/123'))
            with patch.object(g,'staged',return_value=f),patch.object(g,'api',return_value={'id':8}),patch.object(g,'project_api',return_value=current),self.assertRaises(ValueError):g.qa_note(a)

    def test_qa_note_rejects_wrong_file_or_quick_action(self):
        a=args('qa','note-update','--mr','2','--note','123','--file','qa-mr-3.md')
        with self.assertRaises(ValueError):g.qa_note(a)
        a.file='qa-mr-2.md'
        with tempfile.TemporaryDirectory() as temp:
            f=Path(temp)/a.file;f.write_text('## Validação funcional\n/merge\n')
            with patch.object(g,'staged',return_value=f),self.assertRaises(ValueError):g.qa_note(a)

if __name__=='__main__':unittest.main(verbosity=2)
